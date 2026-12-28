import * as GQL from "src/core/generated-graphql";

export type DuplicateImage = GQL.SlimImageDataFragment;

/** One image that stays, and those that are merged into it. */
export interface IImageMerge {
  keep: DuplicateImage;
  others: DuplicateImage[];
}

const mainFile = (image: DuplicateImage) => image.visual_files[0];

export function pixels(image: DuplicateImage) {
  const file = mainFile(image);
  return (file?.width ?? 0) * (file?.height ?? 0);
}

export const fileSize = (image: DuplicateImage) => mainFile(image)?.size ?? 0;

const fileTime = (image: DuplicateImage) =>
  new Date(mainFile(image)?.mod_time ?? 0).getTime();

type Measure = (image: DuplicateImage) => number;

/** The image with the highest value. Of several, the first path wins. */
function highest(group: DuplicateImage[], ...measures: Measure[]) {
  return [...group].sort((a, b) => {
    for (const measure of measures) {
      const diff = measure(b) - measure(a);
      if (diff !== 0) return diff;
    }
    const [pathA, pathB] = [a, b].map((i) => mainFile(i)?.path ?? "");
    if (pathA === pathB) return 0;
    return pathA < pathB ? -1 : 1;
  })[0];
}

export const pickKept = {
  resolution: (group: DuplicateImage[]) => highest(group, pixels, fileSize),
  file: (group: DuplicateImage[]) => highest(group, fileSize, pixels),
  oldest: (group: DuplicateImage[]) => highest(group, (i) => -fileTime(i)),
  youngest: (group: DuplicateImage[]) => highest(group, fileTime),
};

/**
 * Joins the groups that share an image, which an image with files of different
 * phashes can be in, so that each image is in one group: else it could be kept
 * in one and merged away in another.
 */
export function joinSharedGroups(
  groups: DuplicateImage[][]
): DuplicateImage[][] {
  const joined: Map<string, DuplicateImage>[] = [];
  for (const group of groups) {
    const into = new Map(group.map((i) => [i.id, i]));
    for (let n = joined.length - 1; n >= 0; n--) {
      if (group.some((i) => joined[n].has(i.id))) {
        for (const [id, i] of joined[n]) into.set(id, i);
        joined.splice(n, 1);
      }
    }
    joined.push(into);
  }
  return joined.map((g) => [...g.values()]);
}

/** The ticked images, each once, though an image can be in two groups. */
export function tickedImages(
  groups: DuplicateImage[][],
  ticked: Set<string>
): DuplicateImage[] {
  return [
    ...new Map(
      groups
        .flat()
        .filter((i) => ticked.has(i.id))
        .map((i) => [i.id, i])
    ).values(),
  ];
}

/** Merges each group into its best image. */
export function mergeIntoBest(groups: DuplicateImage[][]): IImageMerge[] {
  return joinSharedGroups(groups).map((group) => {
    const keep = pickKept.resolution(group);
    return { keep, others: group.filter((i) => i.id !== keep.id) };
  });
}

/**
 * The details that the kept image gets: tags, performers and URLs of all of
 * them, and what it has no value for from the first one that has. Only what
 * changes is in it. The server does the rest, such as galleries and ratings.
 */
export function mergedValues({ keep, others }: IImageMerge) {
  const values: GQL.ImageUpdateInput = { id: keep.id };

  const join = (get: (image: DuplicateImage) => string[]) => {
    const all = [...new Set([keep, ...others].flatMap(get))];
    return all.length > get(keep).length ? all : undefined;
  };
  const first = <T>(get: (image: DuplicateImage) => T | null | undefined) =>
    get(keep) ? undefined : (others.map(get).find(Boolean) ?? undefined);

  Object.assign(values, {
    tag_ids: join((i) => i.tags.map((t) => t.id)),
    performer_ids: join((i) => i.performers.map((p) => p.id)),
    urls: join((i) => i.urls),
    title: first((i) => i.title),
    code: first((i) => i.code),
    date: first((i) => i.date),
    details: first((i) => i.details),
    photographer: first((i) => i.photographer),
    studio_id: first((i) => i.studio?.id),
  });

  // the server tells an empty value from a missing one
  return Object.fromEntries(
    Object.entries(values).filter(([, v]) => v !== undefined)
  ) as GQL.ImageUpdateInput;
}
