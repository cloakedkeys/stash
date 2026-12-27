import { expect, it } from "vitest";
import { tagColorProps, textColorOn } from "./tagColor";

it("uses the text color that can be read better", () => {
  expect(textColorOn("#000000")).toBe("#ffffff");
  expect(textColorOn("#ffffff")).toBe("#000000");
  expect(textColorOn("#ffff00")).toBe("#000000");
  expect(textColorOn("#0000ff")).toBe("#ffffff");
  // the last gray for white text, and the first for black
  expect(textColorOn("#757575")).toBe("#ffffff");
  expect(textColorOn("#767676")).toBe("#000000");
});

it("does nothing without a color, or with something else", () => {
  expect(tagColorProps("")).toEqual({});
  expect(tagColorProps(null)).toEqual({});
  expect(tagColorProps("red; background: url(x)")).toEqual({});
  expect(tagColorProps("#A1B2C3")).toMatchObject({ "data-color": "#A1B2C3" });
});
