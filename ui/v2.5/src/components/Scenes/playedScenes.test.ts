import { expect, it } from "vitest";
import {
  CriterionModifier,
  FilterMode,
  SortDirectionEnum,
} from "src/core/generated-graphql";
import { ListFilterModel } from "src/models/list-filter/filter";
import { playedScenesFilterHook } from "./playedScenes";

it("limits the filter to played scenes", () => {
  const filter = playedScenesFilterHook(new ListFilterModel(FilterMode.Scenes));
  expect(filter.makeFilter()).toEqual({
    play_count: { modifier: CriterionModifier.GreaterThan, value: 0 },
  });
});

it("can start with the latest", () => {
  const filter = new ListFilterModel(FilterMode.Scenes, undefined, {
    defaultSortBy: "last_played_at",
    defaultSortDir: SortDirectionEnum.Desc,
  });
  expect(filter.makeFindFilter()).toMatchObject({
    sort: "last_played_at",
    direction: SortDirectionEnum.Desc,
  });
});
