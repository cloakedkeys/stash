import {
  FilterMode,
  FindSortInput,
  SortDirectionEnum,
} from "src/core/generated-graphql";

/** A sort for the items that the sorts before it rank the same. */
export interface IThenBy {
  sortBy: string;
  direction: SortDirectionEnum;
}

/** besides the first sort. The server allows three in all. */
export const MAX_THEN_BY = 2;

// the lists whose server query takes several sorts
const MODES = new Set<FilterMode>([FilterMode.Scenes]);

export function supportsThenBy(mode: FilterMode) {
  return MODES.has(mode);
}

/**
 * Leaves out what would have no effect: sorts that were used before, and
 * everything after a random sort.
 */
export function usableThenBy(sortBy: string | undefined, thenBy: IThenBy[]) {
  const ret: IThenBy[] = [];
  const used = [sortBy];
  for (const s of thenBy) {
    if (!sortBy || used.includes("random") || ret.length === MAX_THEN_BY) break;
    if (used.includes(s.sortBy)) continue;
    used.push(s.sortBy);
    ret.push(s);
  }
  return ret;
}

const RANDOM = /^random_(\d+)$/;

/** From the server's form. The seed is of the random sort, if there is one. */
export function parseThenBy(sorts: FindSortInput[]) {
  let seed: number | undefined;
  const thenBy = sorts.map(({ sort, direction }) => {
    const match = sort.match(RANDOM);
    if (match) seed = Number.parseInt(match[1], 10);
    return {
      sortBy: match ? "random" : sort,
      direction: direction ?? SortDirectionEnum.Asc,
    };
  });
  return { thenBy, seed };
}

/** In the web address: "rating:desc,random_123:asc" */
export function encodeThenBy(sorts: FindSortInput[]) {
  return sorts
    .map((s) => `${s.sort}:${s.direction === "DESC" ? "desc" : "asc"}`)
    .join(",");
}

export function decodeThenBy(value: string): FindSortInput[] {
  return value
    .split(",")
    .map((v) => v.split(":"))
    .filter(([sort]) => /^\w+$/.test(sort))
    .map(([sort, dir]) => ({
      sort,
      direction:
        dir === "desc" ? SortDirectionEnum.Desc : SortDirectionEnum.Asc,
    }));
}
