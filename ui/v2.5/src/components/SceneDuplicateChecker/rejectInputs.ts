import * as GQL from "src/core/generated-graphql";

type DuplicateScene = {
  id: string;
  not_duplicate_of: { id: string }[];
};

/**
 * What to send to mark scenes of a group as not duplicates. With ticked scenes,
 * each of these is separated from every other scene of the group, or else all
 * scenes are. Pairs that are marked already are left out, so that undoing this
 * doesn't bring them back.
 */
export function notDuplicateInputs(
  group: DuplicateScene[],
  isTicked: (id: string) => boolean
): GQL.SceneDuplicatePairsInput[] {
  const ticked = group.filter((s) => isTicked(s.id));
  const separate = ticked.length > 0 ? ticked : group;

  const done = new Set<string>();
  const ret: GQL.SceneDuplicatePairsInput[] = [];
  for (const scene of separate) {
    done.add(scene.id);
    const marked = scene.not_duplicate_of.map((s) => s.id);
    const others = group
      .map((s) => s.id)
      .filter((id) => !done.has(id) && !marked.includes(id));
    if (others.length > 0) {
      ret.push({ scene_ids: [scene.id], other_scene_ids: others });
    }
  }
  return ret;
}
