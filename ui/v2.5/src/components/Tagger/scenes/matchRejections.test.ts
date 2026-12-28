import { expect, it } from "vitest";
import {
  isRejected,
  rejectionsByScene,
  visibleResults,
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
