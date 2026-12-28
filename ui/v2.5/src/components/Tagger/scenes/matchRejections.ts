export interface IRejection {
  endpoint: string;
  stash_id: string;
}

export function rejectionKey(endpoint: string, stashID: string) {
  return `${endpoint}\n${stashID}`;
}

/** The rejected matches of each scene, by scene ID. */
export function rejectionsByScene(
  scenes: { id: string; rejected_stash_box_matches: IRejection[] }[]
) {
  const ret = new Map<string, Set<string>>();
  for (const s of scenes) {
    ret.set(
      s.id,
      new Set(
        s.rejected_stash_box_matches.map((r) =>
          rejectionKey(r.endpoint, r.stash_id)
        )
      )
    );
  }
  return ret;
}

export function isRejected(
  rejected: Set<string> | undefined,
  endpoint: string | undefined,
  result: { remote_site_id?: string | null }
) {
  if (!rejected || !endpoint || !result.remote_site_id) return false;
  return rejected.has(rejectionKey(endpoint, result.remote_site_id));
}

/**
 * Leaves out the rejected results, unless the user typed the search or asked
 * to see them. Returns how many were left out.
 */
export function visibleResults<T extends { remote_site_id?: string | null }>(
  results: T[],
  rejected: Set<string> | undefined,
  endpoint: string | undefined,
  showRejected: boolean
) {
  if (showRejected) return { shown: results, hidden: 0 };
  const shown = results.filter((r) => !isRejected(rejected, endpoint, r));
  return { shown, hidden: results.length - shown.length };
}
