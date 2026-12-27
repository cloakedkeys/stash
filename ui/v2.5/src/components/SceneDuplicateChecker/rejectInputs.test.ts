import { expect, it } from "vitest";
import { notDuplicateInputs } from "./rejectInputs";

const scene = (id: string, ...not: string[]) => ({
  id,
  not_duplicate_of: not.map((n) => ({ id: n })),
});
const pairs = (group: ReturnType<typeof scene>[], ticked: string[] = []) =>
  notDuplicateInputs(group, (id) => ticked.includes(id)).flatMap((i) =>
    (i.other_scene_ids as string[]).map((o) => `${i.scene_ids}-${o}`)
  );

it("separates the whole group without ticked scenes", () => {
  expect(pairs([scene("1"), scene("2")])).toEqual(["1-2"]);
  expect(pairs([scene("1"), scene("2"), scene("3")])).toEqual([
    "1-2",
    "1-3",
    "2-3",
  ]);
});

it("only separates ticked scenes, also from each other", () => {
  const group = [scene("1"), scene("2"), scene("3"), scene("4")];
  expect(pairs(group, ["3"])).toEqual(["3-1", "3-2", "3-4"]);
  // 1 and 4 can still be duplicates
  expect(pairs(group, ["2", "3"])).toEqual(["2-1", "2-3", "2-4", "3-1", "3-4"]);
  // ticked scenes of other groups don't count
  expect(pairs([scene("1"), scene("2")], ["9"])).toEqual(["1-2"]);
});

it("leaves out pairs that are marked already", () => {
  const group = [scene("1", "2"), scene("2", "1"), scene("3")];
  expect(pairs(group)).toEqual(["1-3", "2-3"]);
  expect(pairs([scene("1", "2"), scene("2", "1")])).toEqual([]);
});
