import { expect, it } from "vitest";
import * as GQL from "src/core/generated-graphql";
import {
  currentChange,
  isUntrackedMatch,
  refreshedStashIDs,
} from "./stashBoxChanges";

const { Changed, Deleted, Unchanged } = GQL.StashBoxSceneChange;
const box = "https://box";
const ids = (updated_at: string) => [
  {
    endpoint: "https://other",
    stash_id: "x",
    updated_at: "2020-01-01T00:00:00Z",
  },
  { endpoint: box, stash_id: "x", updated_at },
];
const result = (change: GQL.StashBoxSceneChange) => ({
  scene_id: "1",
  stash_id: "x",
  change,
  remote_updated_at: "2025-06-01T00:00:00Z",
  matched_at: "2025-01-01T00:00:00Z",
});

it("shows a change until the scene is saved or the change dismissed", () => {
  const before = ids("2025-01-01T00:00:00Z");
  expect(currentChange(result(Changed), box, before)).toBe(Changed);
  const after = refreshedStashIDs(before, box, "2025-07-01T00:00:00Z");
  expect(currentChange(result(Changed), box, after)).toBe(Unchanged);
  // the match of the other stash-box stays as it is
  expect(after[0]).toEqual(before[0]);
});

it("keeps showing a deleted one, and nothing for another match", () => {
  expect(currentChange(result(Deleted), box, ids("2025-07-01T00:00:00Z"))).toBe(
    Deleted
  );
  const other = [
    { endpoint: box, stash_id: "y", updated_at: "2025-07-01T00:00:00Z" },
  ];
  expect(currentChange(result(Changed), box, other)).toBeUndefined();
});

it("knows matches from before their time was stored", () => {
  expect(isUntrackedMatch("1970-01-01T00:00:00Z")).toBe(true);
  expect(isUntrackedMatch("2024-01-01T00:00:00Z")).toBe(false);
});
