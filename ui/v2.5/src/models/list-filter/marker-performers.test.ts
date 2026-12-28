import { describe, expect, it, vi } from "vitest";
import { createIntl } from "react-intl";
import {
  CriterionModifier,
  FilterMode,
  SavedFilterDataFragment,
} from "src/core/generated-graphql";
import { ListFilterModel } from "./filter";
import { PerformersCriterion } from "./criteria/performers";
import { queryVariables as performerFilterQueryVariables } from "src/components/List/Filters/PerformersFilter";
import { CriterionType } from "./types";
import englishMessages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));

function performerCriterion(filter: ListFilterModel, type: CriterionType) {
  const c = filter.makeCriterion(type) as PerformersCriterion;
  c.modifier = CriterionModifier.Includes;
  c.value = { items: [{ id: "7", label: "Someone" }], excluded: [] };
  return c;
}

const intl = createIntl({
  locale: "en-GB",
  messages: flattenMessages(englishMessages),
});

describe("marker performers (DF-5)", () => {
  it("offers the scene's and the marker's performers as two criteria", () => {
    const filter = new ListFilterModel(FilterMode.SceneMarkers);
    const labels = filter.options.criterionOptions
      .filter((o) => o.type === "performers" || o.type === "marker_performers")
      .map((o) => [o.type, intl.formatMessage({ id: o.messageID })]);
    expect(labels).toEqual([
      ["performers", "Performers (scene)"],
      ["marker_performers", "Performers (marker)"],
    ]);
  });

  it("sends each criterion under its own name", () => {
    const filter = new ListFilterModel(FilterMode.SceneMarkers);
    filter.criteria = [performerCriterion(filter, "marker_performers")];
    expect(filter.makeFilter()).toEqual({
      marker_performers: {
        value: ["7"],
        excludes: [],
        modifier: CriterionModifier.Includes,
      },
    });

    filter.criteria = [performerCriterion(filter, "performers")];
    expect(filter.makeFilter()).toEqual({
      performers: {
        value: ["7"],
        excludes: [],
        modifier: CriterionModifier.Includes,
      },
    });
  });

  it("keeps a saved performers filter meaning the scene's performers", () => {
    const saved: SavedFilterDataFragment = {
      __typename: "SavedFilter",
      id: "1",
      mode: FilterMode.SceneMarkers,
      name: "old",
      find_filter: null,
      object_filter: {
        performers: {
          value: { items: [{ id: "7", label: "Someone" }], excluded: [] },
          modifier: CriterionModifier.IncludesAll,
        },
      },
      ui_options: null,
    };
    const loaded = new ListFilterModel(FilterMode.SceneMarkers);
    loaded.configureFromSavedFilter(saved);
    expect(loaded.makeFilter()).toEqual({
      performers: {
        value: ["7"],
        excludes: [],
        modifier: CriterionModifier.IncludesAll,
      },
    });
    expect(loaded.criteria[0].getLabel(intl)).toContain("Performers (scene)");
  });

  it("keeps the marker performers criterion through the web address", () => {
    const filter = new ListFilterModel(FilterMode.SceneMarkers);
    filter.criteria = [performerCriterion(filter, "marker_performers")];
    const loaded = new ListFilterModel(FilterMode.SceneMarkers);
    loaded.configureFromQueryString(decodeURI(filter.makeQueryParameters()));
    expect(loaded.makeFilter()).toEqual(filter.makeFilter());
  });

  it("does not narrow the marker-performers sidebar list to scene performers", () => {
    const empty = new ListFilterModel(FilterMode.SceneMarkers);
    expect(
      performerFilterQueryVariables("Bob", empty, "marker_performers")
        .performer_filter
    ).toEqual({});
    expect(
      performerFilterQueryVariables("Bob", empty, "performers").performer_filter
    ).toHaveProperty("marker_count");

    const filtered = new ListFilterModel(FilterMode.SceneMarkers);
    filtered.criteria = [performerCriterion(filtered, "marker_performers")];
    expect(
      performerFilterQueryVariables("Bob", filtered, "marker_performers")
        .performer_filter
    ).toEqual({});
  });
});
