import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { CriterionModifier } from "src/core/generated-graphql";
import {
  CriterionValue,
  ModifierCriterion,
} from "src/models/list-filter/criteria/criterion";
import { ListFilterModel } from "src/models/list-filter/filter";
import { CriterionType } from "src/models/list-filter/types";
import messages from "src/locales/en-GB.json";
import { SceneDuplicateChecker } from "./SceneDuplicateChecker";

const page = vi.hoisted(() => ({
  search: "",
  groups: [] as GQL.SlimSceneDataFragment[][],
  loaded: false,
  push: vi.fn(),
  duplicates: vi.fn(),
}));

// has its own test, and needs a server and messages
vi.mock("./NotDuplicates", () => ({ NotDuplicatesButton: () => null }));
vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
vi.mock("react-router-dom", () => ({
  useHistory: () => ({
    location: { search: page.search },
    push: page.push,
  }),
  Link: () => null,
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({ configuration: { interface: {} } }),
}));
vi.mock("src/core/generated-graphql", async (importOriginal) => ({
  ...(await importOriginal<typeof import("src/core/generated-graphql")>()),
  useFindDuplicateScenesQuery: (options: unknown) => {
    page.duplicates(options);
    if (page.loaded) {
      return {
        data: { findDuplicateScenes: page.groups },
        loading: false,
        refetch: vi.fn(),
      };
    }
    // still loading: the page stops at the spinner, after the query is made
    return { data: undefined, loading: true, refetch: vi.fn() };
  },
  useFindScenesQuery: () => ({ data: undefined }),
}));

function render() {
  return renderToStaticMarkup(
    <IntlProvider
      locale="en-GB"
      messages={{
        "actions.merge_metadata_into_this":
          messages.actions.merge_metadata_into_this,
      }}
      onError={() => {}}
    >
      <SceneDuplicateChecker />
    </IntlProvider>
  );
}

function sentVariables(search: string) {
  page.search = search;
  render();
  expect(page.duplicates).toHaveBeenCalled();
  const options = page.duplicates.mock.calls.at(-1)![0] as {
    variables: GQL.FindDuplicateScenesQueryVariables;
  };
  return options.variables;
}

// Builds a link the way the scenes list does, so a filter copied from there
// works here too.
function sceneListQuery(
  ...criteria: [CriterionType, CriterionModifier, CriterionValue][]
) {
  const filter = new ListFilterModel(GQL.FilterMode.Scenes);
  for (const [type, modifier, value] of criteria) {
    const c = filter.makeCriterion(type) as ModifierCriterion<CriterionValue>;
    c.modifier = modifier;
    c.value = value;
    filter.criteria.push(c);
  }
  return "?" + filter.makeQueryParameters();
}

beforeEach(() => {
  vi.clearAllMocks();
  page.loaded = false;
  page.groups = [];
});

describe("duplicate checker scene filter", () => {
  it("sends no scene filter when the address has none", () => {
    const variables = sentVariables("?distance=4&durationDiff=5");
    expect(variables).toEqual({
      distance: 4,
      duration_diff: 5,
      scene_filter: undefined,
    });
  });

  it("sends the organized criterion from the address", () => {
    const search = sceneListQuery([
      "organized",
      CriterionModifier.Equals,
      "false",
    ]);
    expect(sentVariables(search).scene_filter).toEqual({ organized: false });
  });

  it("sends a path that excludes a folder, with characters that need escaping", () => {
    const search = sceneListQuery([
      "path",
      CriterionModifier.Excludes,
      "/media/deep fakes & {edits}=+#;?",
    ]);
    expect(sentVariables(search).scene_filter).toEqual({
      path: {
        modifier: CriterionModifier.Excludes,
        value: "/media/deep fakes & {edits}=+#;?",
      },
    });
  });

  it("sends an excluded tag together with a minimum duration", () => {
    const search = sceneListQuery(
      [
        "tags",
        CriterionModifier.Excludes,
        {
          items: [{ id: "12", label: "Not a duplicate" }],
          excluded: [],
          depth: 0,
        },
      ],
      [
        "duration",
        CriterionModifier.GreaterThan,
        { value: 10, value2: undefined },
      ]
    );
    expect(sentVariables(search).scene_filter).toEqual({
      tags: {
        modifier: CriterionModifier.Excludes,
        value: ["12"],
        excludes: [],
        depth: 0,
      },
      duration: {
        modifier: CriterionModifier.GreaterThan,
        value: 10,
        value2: undefined,
      },
    });
  });

  it("shows the filter row with the criteria from the address", () => {
    page.loaded = true;
    page.search = sceneListQuery([
      "path",
      CriterionModifier.Excludes,
      "deepfakes",
    ]);
    const html = render();
    expect(html).toContain("dupe_check.scene_filter");
    expect(html).toContain("search_filter.edit_filter");
    // one tag for the one criterion (its text needs the real messages)
    expect(html.match(/class="[^"]*\btag-item\b/g)).toHaveLength(1);
  });
});

it("labels each duplicate row as merging others metadata into that scene", () => {
  page.loaded = true;
  page.search = "";
  page.groups = [
    [
      {
        id: "1",
        title: "Puppies Playing",
        files: [],
        paths: {},
        performers: [],
        tags: [],
        groups: [],
        galleries: [],
        scene_markers: [],
      } as unknown as GQL.SlimSceneDataFragment,
    ],
  ];
  const html = render();
  expect(html).toContain('data-action="merge"');
  expect(html).toContain("Merge metadata into this");
});
