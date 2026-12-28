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

export type ReportChoice = "ask" | "always" | "never";

export interface IReportChoice {
  endpoint: string;
  choice: Exclude<ReportChoice, "ask">;
}

/** Whether to report a wrong match to a stash-box: ask unless remembered. */
export function reportChoice(
  choices: IReportChoice[] | undefined,
  endpoint: string
): ReportChoice {
  return choices?.find((c) => c.endpoint === endpoint)?.choice ?? "ask";
}

/** The remembered choices with the one for endpoint changed. */
export function withReportChoice(
  choices: IReportChoice[] | undefined,
  endpoint: string,
  choice: ReportChoice
): IReportChoice[] {
  const rest = (choices ?? []).filter((c) => c.endpoint !== endpoint);
  return choice === "ask" ? rest : [...rest, { endpoint, choice }];
}

/**
 * What "Wrong match" does: report without asking only when the user chose
 * always for this stash-box, ask if nothing was chosen, and never ask when
 * there is nothing to send.
 */
export function wrongMatchAction(
  fingerprintCount: number,
  choice: ReportChoice
): "report" | "dont_report" | "ask" {
  if (fingerprintCount === 0 || choice === "never") return "dont_report";
  return choice === "always" ? "report" : "ask";
}

/**
 * The choices the settings offer for a stash-box. "Always" can only come from
 * the dialog, so that nothing is reported before it was answered once; the
 * settings keep it while it is chosen.
 */
export function reportChoiceOptions(current: ReportChoice): ReportChoice[] {
  return current === "always" ? ["ask", "always", "never"] : ["ask", "never"];
}

export interface IReportFingerprint {
  algorithm: string;
  hash: string;
  duration: number;
}

const reportedAlgorithms = ["OSHASH", "PHASH"];

/**
 * The fingerprints a wrong match report would send, as the server picks
 * them: each of the scene's oshashes and phashes that the stash-box scene has
 * exactly, with at least one submission. A scene that is part of a file has
 * none, because the fingerprints are the whole file's.
 */
export function wrongMatchFingerprints(
  scene: {
    files: {
      duration: number;
      fingerprints: { type: string; value: string }[];
    }[];
  },
  result: {
    fingerprints?:
      | { algorithm: string; hash: string; submissions: number }[]
      | null;
  },
  isPart: boolean
): IReportFingerprint[] {
  if (isPart) return [];
  const remote = new Set(
    (result.fingerprints ?? [])
      .filter((f) => f.submissions > 0)
      .map((f) => `${f.algorithm.toUpperCase()} ${f.hash}`)
  );
  const ret: IReportFingerprint[] = [];
  for (const file of scene.files) {
    const duration = Math.trunc(file.duration);
    if (duration === 0) continue;
    for (const fp of file.fingerprints) {
      const algorithm = fp.type.toUpperCase();
      if (!reportedAlgorithms.includes(algorithm)) continue;
      if (!remote.has(`${algorithm} ${fp.value}`)) continue;
      if (ret.some((r) => r.algorithm === algorithm && r.hash === fp.value)) {
        continue;
      }
      ret.push({ algorithm, hash: fp.value, duration });
    }
  }
  return ret;
}
