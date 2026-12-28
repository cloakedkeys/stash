import { describe, expect, it, vi } from "vitest";
import { savedFilterFields } from "src/core/StashService";
import {
  FilterMode,
  SavedFilterDataFragment,
  SortDirectionEnum,
} from "src/core/generated-graphql";
import { SceneQueue } from "../sceneQueue";
import { ListFilterModel } from "./filter";

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));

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

  it("takes the first sort from them, as the API does", () => {
    const saved = new ListFilterModel(FilterMode.Scenes);
    saved.configureFromSavedFilter({
      find_filter: {
        sorts: [
          { sort: "rating", direction: Asc },
          { sort: "title", direction: Asc },
        ],
      },
    } as unknown as SavedFilterDataFragment);
    expect(saved.sortBy).toBe("rating");
    expect(saved.sortDirection).toBe(Asc);
    expect(saved.makeFindFilter().sorts).toEqual([
      { sort: "rating", direction: Asc },
      { sort: "title", direction: Asc },
    ]);
  });

  it("keeps them when a saved filter is renamed or made the default", () => {
    const sorts = [
      { sort: "rating", direction: Desc, __typename: "FindSort" },
      { sort: "random_5", direction: Asc, __typename: "FindSort" },
    ];
    const fields = savedFilterFields({
      mode: FilterMode.Scenes,
      find_filter: { sort: "rating", direction: Desc, sorts },
    } as unknown as SavedFilterDataFragment);
    expect(fields.find_filter?.sorts).toEqual([
      { sort: "rating", direction: Desc },
      { sort: "random_5", direction: Asc },
    ]);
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

  it.each(Object.values(FilterMode))("is for every list: %s", (mode) => {
    const filter = sorted(mode).setThenBy([{ sortBy: "date", direction: Asc }]);
    const sorts = [
      { sort: "rating", direction: Desc },
      { sort: "date", direction: Asc },
    ];
    expect(filter.makeFindFilter().sorts).toEqual(sorts);

    const fromURL = new ListFilterModel(mode);
    fromURL.configureFromQueryString(filter.makeQueryParameters());
    expect(fromURL.makeFindFilter().sorts).toEqual(sorts);

    const saved = new ListFilterModel(mode);
    saved.configureFromSavedFilter({
      find_filter: filter.makeFindFilter(),
    } as unknown as SavedFilterDataFragment);
    expect(saved.makeFindFilter().sorts).toEqual(sorts);
  });

  it("keeps a saved filter from before as it was", () => {
    const saved = new ListFilterModel(FilterMode.Galleries);
    saved.configureFromSavedFilter({
      find_filter: { sort: "date", direction: Desc },
    } as unknown as SavedFilterDataFragment);
    const find = saved.makeFindFilter();
    expect(find.sort).toBe("date");
    expect(find.direction).toBe(Desc);
    expect(find).not.toHaveProperty("sorts");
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
