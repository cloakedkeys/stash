import { expect, it } from "vitest";
import { namesToCreate, splitPastedTags } from "./tagPaste";

it("splits at commas, semicolons and new lines", () => {
  expect(splitPastedTags("Red hair, Beach;Outdoor\r\nSummer\n")).toEqual([
    "Red hair",
    "Beach",
    "Outdoor",
    "Summer",
  ]);
});

it("skips empty and repeated names", () => {
  expect(splitPastedTags("Beach,, beach ; Sea")).toEqual(["Beach", "Sea"]);
});

it("leaves a single name alone", () => {
  expect(splitPastedTags("Red hair")).toBeUndefined();
  expect(splitPastedTags("Red hair\n")).toBeUndefined();
  expect(splitPastedTags(" , ")).toBeUndefined();
});

it("doesn't create the name of the tag being edited", () => {
  expect(namesToCreate(["Hair", "Long"], " hair ")).toEqual({
    create: ["Long"],
    skipped: ["Hair"],
  });
  expect(namesToCreate(["Hair", "Long"])).toEqual({
    create: ["Hair", "Long"],
    skipped: [],
  });
});
