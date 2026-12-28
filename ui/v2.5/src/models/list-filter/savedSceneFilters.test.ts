import { readFileSync, writeFileSync } from "node:fs";
import { expect, it } from "vitest";
import { CriterionModifier, FilterMode } from "src/core/generated-graphql";
import { Criterion, ModifierCriterion } from "./criteria/criterion";
import { CustomFieldsCriterion } from "./criteria/custom-fields";
import { ListFilterModel } from "./filter";
import { SceneListFilterOptions } from "./scenes";

// The server reads saved filters of scenes for DLNA (pkg/savedfilter). Its
// tests use this file, which has each kind of condition as it's saved, and as
// it's sent to the server. If this test fails because the format has changed,
// run it with UPDATE_SAVED_FILTERS=1, then change the server to match.
const path = new URL(
  "../../../../../pkg/savedfilter/testdata/scene_filters.json",
  import.meta.url
);

const {
  Equals,
  Includes,
  IncludesAll,
  Between,
  GreaterThan,
  IsNull,
  Excludes,
} = CriterionModifier;
const labeled = (...ids: string[]) =>
  ids.map((id) => ({ id, label: `Name ${id}` }));
const hierarchical = {
  items: labeled("1", "2"),
  excluded: labeled("3"),
  depth: -1,
};
const range = { value: 10, value2: 20 };

// one or more values for each kind, by the class of the condition
const samples: Record<string, [CriterionModifier, unknown][]> = {
  StringCriterion: [
    [Includes, "some text"],
    [IsNull, ""],
  ],
  PathCriterion: [[Includes, "/videos"]],
  CaptionCriterion: [
    [Includes, "Deutsch"],
    [Excludes, "Unknown"],
    [IsNull, ""],
  ],
  BooleanCriterion: [
    [Equals, "true"],
    [Equals, "false"],
  ],
  IsMissingCriterion: [[Equals, "title"]],
  ResolutionCriterion: [
    [GreaterThan, "1080p"],
    [Equals, "4k"],
  ],
  OrientationCriterion: [[Equals, ["Landscape", "Square"]]],
  NumberCriterion: [
    [Between, range],
    [GreaterThan, { value: 5 }],
    [IsNull, {}],
  ],
  DateCriterion: [
    [Between, { value: "2020-01-01", value2: "2021-01-01" }],
    [GreaterThan, { value: "2020-01-01" }],
  ],
  TimestampCriterion: [
    [Between, { value: "2020-01-01 10:30", value2: "2021-01-01" }],
    [GreaterThan, { value: "2020-01-01" }],
  ],
  IHierarchicalLabeledIdCriterion: [
    [IncludesAll, hierarchical],
    [Equals, { items: labeled("1"), excluded: [], depth: -1 }],
    [IsNull, { items: [], excluded: [], depth: 0 }],
  ],
  FolderCriterion: [[Includes, hierarchical]],
  PerformersCriterion: [
    [Includes, { items: labeled("1", "2"), excluded: labeled("3") }],
  ],
  ILabeledIdCriterion: [[Includes, labeled("1", "2")]],
  PhashCriterion: [[Equals, { value: "abcdef", distance: 4 }]],
  DuplicatedCriterion: [[Equals, { phash: true, url: false }]],
  StashIDCriterion: [[Equals, { endpoint: "https://box", stashID: "x-y" }]],
};
// the ones that work like another one
const sameAs: Record<string, string> = {
  StringBooleanCriterion: "BooleanCriterion",
  HasMarkersCriterion: "BooleanCriterion",
  OrganizedCriterion: "BooleanCriterion",
  WatchLaterCriterion: "BooleanCriterion",
  InteractiveCriterion: "BooleanCriterion",
  FavoriteStudioCriterion: "BooleanCriterion",
  PerformerFavoriteCriterion: "BooleanCriterion",
  RatingCriterion: "NumberCriterion",
  DurationCriterion: "NumberCriterion",
  TagsCriterion: "IHierarchicalLabeledIdCriterion",
  StudiosCriterion: "IHierarchicalLabeledIdCriterion",
  GroupsCriterion: "IHierarchicalLabeledIdCriterion",
  GalleriesCriterion: "ILabeledIdCriterion",
};

function make(type: string, modifier: CriterionModifier, value: unknown) {
  const option = SceneListFilterOptions.criterionOptions.find(
    (o) => o.type === type
  )!;
  const c = option.makeCriterion() as ModifierCriterion<never>;
  c.modifier = modifier;
  c.value = structuredClone(value) as never;
  return c;
}

function filterOf(...criteria: Criterion[]) {
  const filter = new ListFilterModel(FilterMode.Scenes);
  filter.criteria = criteria;
  // as they come from the API
  return JSON.parse(
    JSON.stringify({
      saved: filter.makeSavedFilter(),
      sent: filter.makeFilter(),
    })
  );
}

function inGroup(group: string, c: Criterion) {
  c.filterGroup = group;
  return c;
}

function allFilters() {
  const ret: Record<string, unknown> = {};
  for (const option of SceneListFilterOptions.criterionOptions) {
    const c = option.makeCriterion();
    if (c instanceof CustomFieldsCriterion) {
      c.value = [{ field: "f", modifier: Equals, value: ["x"] }];
      ret[option.type] = filterOf(c);
      continue;
    }

    const kind = c.constructor.name;
    const values = samples[sameAs[kind] ?? kind];
    expect(values, `no sample for ${option.type} (${kind})`).toBeDefined();
    values.forEach(([modifier, value], i) => {
      ret[`${option.type} ${i + 1}`] = filterOf(
        make(option.type, modifier, value)
      );
    });
  }

  const title = (v: string) => make("title", Includes, v);
  ret["same kind twice"] = filterOf(title("a"), title("b"));
  ret.groups = filterOf(
    make("organized", Equals, "true"),
    inGroup("any:1", title("a")),
    inGroup("any:1", title("b")),
    inGroup("none:1", make("tags", Includes, hierarchical)),
    inGroup("none:1", make("rating100", GreaterThan, { value: 60 }))
  );
  return ret;
}

it("saves and sends each kind of condition as the server expects", () => {
  const all = allFilters();
  if (process.env.UPDATE_SAVED_FILTERS) {
    writeFileSync(path, `${JSON.stringify(all, null, 2)}\n`);
  }
  expect(all).toEqual(JSON.parse(readFileSync(path, "utf8")));
});
