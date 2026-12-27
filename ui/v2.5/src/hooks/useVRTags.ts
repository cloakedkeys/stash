import { useMemo } from "react";
import * as GQL from "src/core/generated-graphql";
import { IUIConfig } from "src/core/config";
import { useConfigurationContext } from "./Config";

interface ISceneTag {
  id: string;
  name: string;
  parent_count: number;
}

const { Equals, Includes } = GQL.CriterionModifier;

/** The tags of VR scenes. The setting used to be the name of a single tag. */
export function useVRTagIDs(
  ui: Pick<IUIConfig, "vrTag" | "vrTagIds"> | undefined
) {
  const { vrTagIds, vrTag } = ui ?? {};

  const byName = GQL.useFindTagsForSelectQuery({
    skip: !!vrTagIds || !vrTag,
    variables: {
      tag_filter: { name: { value: vrTag ?? "", modifier: Equals } },
    },
  });

  return useMemo(
    () =>
      vrTagIds ??
      byName.data?.findTags.tags
        .filter((t) => t.name === vrTag)
        .map((t) => t.id) ??
      [],
    [vrTagIds, vrTag, byName.data]
  );
}

/** Returns true if one of the tags is a VR tag, or below one. */
export function useHasVRTag(tags: ISceneTag[]) {
  const { configuration } = useConfigurationContext();
  const ids = useVRTagIDs(configuration?.ui);
  const isVRTag = tags.some((t) => ids.includes(t.id));

  const subTags = GQL.useFindTagsForSelectQuery({
    skip: isVRTag || !ids.length || !tags.some((t) => t.parent_count > 0),
    variables: {
      filter: { per_page: -1 },
      tag_filter: { parents: { value: ids, modifier: Includes, depth: -1 } },
    },
  });

  return (
    isVRTag ||
    !!subTags.data?.findTags.tags.some((s) => tags.some((t) => t.id === s.id))
  );
}
