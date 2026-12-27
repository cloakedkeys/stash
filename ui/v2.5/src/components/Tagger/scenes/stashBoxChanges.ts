import * as GQL from "src/core/generated-graphql";

type Change = GQL.StashBoxSceneChangeResult;
type StashIDs = { endpoint: string; stash_id: string; updated_at: string }[];

/**
 * The result of a check as it is now. Saving the scene, or dismissing the
 * change, sets the time of the match again, so an earlier change is done with.
 */
export function currentChange(
  result: Change,
  endpoint: string,
  stashIDs: StashIDs
): GQL.StashBoxSceneChange | undefined {
  const match = stashIDs.find(
    (s) => s.endpoint === endpoint && s.stash_id === result.stash_id
  );
  // matched with something else since
  if (!match) return undefined;

  if (
    result.change === GQL.StashBoxSceneChange.Changed &&
    result.remote_updated_at &&
    new Date(match.updated_at) >= new Date(result.remote_updated_at)
  ) {
    return GQL.StashBoxSceneChange.Unchanged;
  }
  return result.change;
}

/** Matches from before Stash stored their time have one in 1970. */
export function isUntrackedMatch(matchedAt: string) {
  return new Date(matchedAt).getUTCFullYear() <= 1970;
}

/** The stash IDs with the match of this stash-box marked as seen now. */
export function refreshedStashIDs(
  stashIDs: StashIDs,
  endpoint: string,
  now: string
) {
  return stashIDs.map(({ endpoint: e, stash_id, updated_at }) => ({
    endpoint: e,
    stash_id,
    updated_at: e === endpoint ? now : updated_at,
  }));
}
