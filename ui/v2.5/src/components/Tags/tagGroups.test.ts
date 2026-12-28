import { expect, it } from "vitest";
import { groupByParent } from "./tagGroups";

const hair = { id: "1", name: "Hair", sort_name: "2" };
const dress = { id: "2", name: "Dress", sort_name: "10" };
const tag = (id: string, parents: (typeof hair)[] = []) => ({ id, parents });

const show = (tags: ReturnType<typeof tag>[], searching: boolean) =>
  groupByParent(tags, searching).map(
    (g) => `${g.parent?.name ?? "-"}: ${g.tags.map((t) => t.id).join(" ")}`
  );

const tags = [
  tag("long", [hair]),
  tag("red", [dress, hair]),
  tag("other"),
  tag("short", [dress]),
  tag("another"),
];

it("lists tags without a parent first, then the groups by sort name", () => {
  expect(show(tags, false)).toEqual([
    "-: other another",
    "Hair: long red",
    "Dress: red short",
  ]);
});

it("keeps the best match first while searching", () => {
  expect(show(tags, true)).toEqual([
    "Hair: long red",
    "Dress: red short",
    "-: other another",
  ]);
});

it("has no empty groups", () => {
  expect(show([], false)).toEqual([]);
  expect(show([tag("red", [dress])], false)).toEqual(["Dress: red"]);
});
