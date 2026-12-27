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

/** Merges each group into its best image. */
export function mergeIntoBest(groups: DuplicateImage[][]): IImageMerge[] {
  return groups.map((group) => {
    const keep = pickKept.resolution(group);
    return { keep, others: group.filter((i) => i !== keep) };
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
