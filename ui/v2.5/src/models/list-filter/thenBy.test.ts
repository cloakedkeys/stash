import { describe, expect, it } from "vitest";
import {
  FilterMode,
  SavedFilterDataFragment,
  SortDirectionEnum,
} from "src/core/generated-graphql";
import { SceneQueue } from "../sceneQueue";
import { ListFilterModel } from "./filter";

const { Asc, Desc } = SortDirectionEnum;

function sorted(mode = FilterMode.Scenes) {
  const filter = new ListFilterModel(mode);
  filter.sortBy = "rating";
  filter.sortDirection = Desc;
  return filter;
}

describe("more sorts of a list", () => {
  it("doesn't send any without them", () => {
    expect(sorted().makeFindFilter()).not.toHaveProperty("sorts");
    expect(sorted().makeQueryParameters()).not.toContain("thenby");
  });

  it("sends all sorts, also through the web address and the queue", () => {
    const filter = sorted().setThenBy([
      { sortBy: "date", direction: Desc },
      { sortBy: "random", direction: Asc },
    ]);
    const find = filter.makeFindFilter();
    expect(find.sorts).toEqual([
      { sort: "rating", direction: Desc },
      { sort: "date", direction: Desc },
      { sort: `random_${filter.randomSeed}`, direction: Asc },
    ]);
    expect(filter.randomSeed).toBeGreaterThanOrEqual(0);

    const fromURL = new ListFilterModel(FilterMode.Scenes);
    fromURL.configureFromQueryString(filter.makeQueryParameters());
    expect(fromURL.makeFindFilter().sorts).toEqual(find.sorts);

    const link = SceneQueue.fromListFilterModel(filter).makeLink("1", {});
    const queue = SceneQueue.fromQueryParameters(
      new URLSearchParams(link.split("?")[1])
    );
    expect(queue.query?.makeFindFilter().sorts).toEqual(find.sorts);

    const saved = new ListFilterModel(FilterMode.Scenes);
    saved.configureFromSavedFilter({
      find_filter: find,
    } as unknown as SavedFilterDataFragment);
    expect(saved.makeFindFilter().sorts).toEqual(find.sorts);
  });

  it("doesn't keep them for a saved filter or address without them", () => {
    const filter = sorted().setThenBy([{ sortBy: "date", direction: Asc }]);
    filter.configureFromQueryString("sortby=title");
    expect(filter.makeFindFilter()).not.toHaveProperty("sorts");
  });

  it("leaves out sorts without an effect", () => {
    const thenBy = [
      { sortBy: "rating", direction: Asc },
      { sortBy: "random", direction: Asc },
      { sortBy: "date", direction: Asc },
    ];
    const filter = sorted().setThenBy(thenBy);
    expect(filter.getThenBy().map((s) => s.sortBy)).toEqual(["random"]);

    // "Play random" changes the first sort
    filter.sortBy = "random";
    expect(filter.makeFindFilter()).not.toHaveProperty("sorts");
  });

  it("is only for lists whose server query has it", () => {
    const filter = sorted(FilterMode.Galleries).setThenBy([
      { sortBy: "date", direction: Asc },
    ]);
    expect(filter.makeFindFilter()).not.toHaveProperty("sorts");
  });

  it("only gives the random sort a new seed on request", () => {
    const filter = sorted().setThenBy([{ sortBy: "random", direction: Asc }]);
    filter.makeFindFilter();
    const seed = filter.randomSeed;
    expect(
      filter.setThenBy(filter.thenBy).makeFindFilter().sorts?.[1].sort
    ).toBe(`random_${seed}`);
    expect(filter.reshuffleRandomSort().randomSeed).toBe(-1);
  });
});
