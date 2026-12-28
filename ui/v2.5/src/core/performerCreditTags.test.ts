import { describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { TagsCriterion } from "src/models/list-filter/criteria/tags";
import { ListFilterModel } from "src/models/list-filter/filter";
import { creditTags, usePerformerFilterHook } from "./performers";

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));

const performer = { id: "9", name: "Jane Doe" } as GQL.PerformerDataFragment;

type Output = GQL.SceneFilterType;

function sceneFilter(
  modifier: GQL.CriterionModifier,
  ids: string[],
  more: Partial<TagsCriterion["value"]> = {}
) {
  const filter = new ListFilterModel(GQL.FilterMode.Scenes);
  const tags = filter.makeCriterion("tags") as TagsCriterion;
  tags.modifier = modifier;
  tags.value = {
    items: ids.map((id) => ({ id, label: `Tag ${id}` })),
    excluded: [],
    depth: 0,
    ...more,
  };
  filter.criteria.push(tags);
  return filter;
}

describe("performer page: tags apply to this performer", () => {
  it("turns the tags the scenes must all have into a condition on the performer's credit", () => {
    const filter = usePerformerFilterHook(
      performer,
      true
    )(sceneFilter(GQL.CriterionModifier.IncludesAll, ["1", "2"]));
    const output: Output = filter.makeFilter();
    expect(output.tags).toBeUndefined();
    expect(output.performer_credit).toEqual({
      performer_ids: ["9"],
      tag_ids: ["1", "2"],
      include_scene_tags: true,
    });
    // the performer is still required, as on the page without the switch
    expect(output.performers?.value).toEqual(["9"]);
  });

  it("turns a single tag the scenes must have", () => {
    const output: Output = creditTags(
      sceneFilter(GQL.CriterionModifier.Includes, ["1"]),
      "9"
    ).makeFilter();
    expect(output.performer_credit?.tag_ids).toEqual(["1"]);
  });

  it("leaves the tags on the scene when the switch is off", () => {
    const output: Output = usePerformerFilterHook(performer)(
      sceneFilter(GQL.CriterionModifier.IncludesAll, ["1", "2"])
    ).makeFilter();
    expect(output.performer_credit).toBeUndefined();
    expect(output.tags?.value).toEqual(["1", "2"]);
  });

  it.each<
    [string, GQL.CriterionModifier, string[], Partial<TagsCriterion["value"]>]
  >([
    ["any of several tags", GQL.CriterionModifier.Includes, ["1", "2"], {}],
    [
      "excluded tags",
      GQL.CriterionModifier.IncludesAll,
      ["1"],
      { excluded: [{ id: "3", label: "Tag 3" }] },
    ],
    ["sub-tags", GQL.CriterionModifier.IncludesAll, ["1"], { depth: -1 }],
    ["no tags", GQL.CriterionModifier.IncludesAll, [], {}],
  ])("can't turn %s, and leaves them", (_, modifier, ids, more) => {
    const output: Output = creditTags(
      sceneFilter(modifier, ids, more),
      "9"
    ).makeFilter();
    expect(output.performer_credit).toBeUndefined();
  });
});
