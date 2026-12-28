import { expect, it } from "vitest";
import {
  isRejected,
  rejectionsByScene,
  reportChoice,
  reportChoiceOptions,
  visibleResults,
  withReportChoice,
  wrongMatchAction,
  wrongMatchFingerprints,
} from "./matchRejections";

const box = "https://box/graphql";
const rejected = rejectionsByScene([
  { id: "1", rejected_stash_box_matches: [{ endpoint: box, stash_id: "b" }] },
]).get("1");
const results = [{ remote_site_id: "a" }, { remote_site_id: "b" }];

it("hides rejected matches of a fingerprint search", () => {
  expect(visibleResults(results, rejected, box, false)).toEqual({
    shown: [{ remote_site_id: "a" }],
    hidden: 1,
  });
});

it("shows them when asked, or when typed", () => {
  expect(visibleResults(results, rejected, box, true)).toEqual({
    shown: results,
    hidden: 0,
  });
});

it("only counts the same stash-box", () => {
  expect(isRejected(rejected, "https://other/graphql", results[1])).toBe(false);
  expect(isRejected(rejected, box, results[1])).toBe(true);
  expect(visibleResults(results, rejected, undefined, false).hidden).toBe(0);
});

it("remembers a report choice per stash-box", () => {
  expect(reportChoice(undefined, box)).toBe("ask");
  let choices = withReportChoice(undefined, box, "always");
  choices = withReportChoice(choices, "https://other/graphql", "never");
  expect(reportChoice(choices, box)).toBe("always");
  expect(reportChoice(choices, "https://other/graphql")).toBe("never");
  choices = withReportChoice(choices, box, "ask");
  expect(reportChoice(choices, box)).toBe("ask");
  expect(choices).toEqual([
    { endpoint: "https://other/graphql", choice: "never" },
  ]);
});

it("reports only exact fingerprints with submissions", () => {
  const scene = {
    files: [
      {
        duration: 61.7,
        fingerprints: [
          { type: "oshash", value: "os" },
          { type: "phash", value: "ph" },
          { type: "md5", value: "md" },
        ],
      },
      // a second file with the same oshash is sent once
      { duration: 30, fingerprints: [{ type: "oshash", value: "os" }] },
    ],
  };
  const result = {
    fingerprints: [
      { algorithm: "OSHASH", hash: "os", submissions: 1 },
      { algorithm: "PHASH", hash: "ph", submissions: 0 },
      { algorithm: "MD5", hash: "md", submissions: 3 },
    ],
  };
  expect(wrongMatchFingerprints(scene, result, false)).toEqual([
    { algorithm: "OSHASH", hash: "os", duration: 61 },
  ]);
  expect(wrongMatchFingerprints(scene, result, true)).toEqual([]);
  expect(wrongMatchFingerprints(scene, {}, false)).toEqual([]);
});

it("asks unless a choice is remembered, and never with nothing to send", () => {
  expect(wrongMatchAction(2, "ask")).toBe("ask");
  expect(wrongMatchAction(2, "always")).toBe("report");
  expect(wrongMatchAction(2, "never")).toBe("dont_report");
  expect(wrongMatchAction(0, "ask")).toBe("dont_report");
  expect(wrongMatchAction(0, "always")).toBe("dont_report");
});

it("offers always in the settings only once the dialog chose it", () => {
  expect(reportChoiceOptions("ask")).toEqual(["ask", "never"]);
  expect(reportChoiceOptions("never")).toEqual(["ask", "never"]);
  expect(reportChoiceOptions("always")).toEqual(["ask", "always", "never"]);
});
