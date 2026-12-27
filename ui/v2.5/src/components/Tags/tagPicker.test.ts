import { describe, expect, it } from "vitest";
import { canCreateTag, favoritesFirst, mayMissExactTag } from "./tagPicker";

const tag = (name: string, favorite = false, aliases: string[] = []) => ({
  name,
  favorite,
  aliases,
});

describe("favoritesFirst", () => {
  const names = (input: string, tags: ReturnType<typeof tag>[]) =>
    favoritesFirst(input, tags).map((t) => t.name);

  it("moves favourites to the top and keeps the order", () => {
    const tags = [tag("A"), tag("B"), tag("C", true), tag("D"), tag("E", true)];
    expect(names("", tags)).toEqual(["C", "E", "A", "B", "D"]);
  });

  it("keeps the tag with the typed name first", () => {
    const tags = [tag("Red"), tag("Red dress"), tag("Red hair", true)];
    expect(names("red", tags)).toEqual(["Red", "Red hair", "Red dress"]);
  });
});

describe("mayMissExactTag", () => {
  const favorites = [tag("Red dress", true), tag("Red hair", true)];

  it("asks for the exact tag if the list is full without it", () => {
    expect(mayMissExactTag("red", favorites, 2)).toBe(true);
    expect(mayMissExactTag("red", [tag("Red"), tag("Red hair")], 2)).toBe(
      false
    );
    expect(mayMissExactTag("red", favorites, 3)).toBe(false);
    expect(mayMissExactTag(" ", favorites, 2)).toBe(false);
  });
});

describe("canCreateTag", () => {
  it("doesn't offer the name of the tag that's being edited", () => {
    expect(canCreateTag(" blue", [], [], "Blue ")).toBe(false);
    expect(canCreateTag("blue", [], [], "Red")).toBe(true);
    expect(canCreateTag("blue", [], [], "")).toBe(true);
  });

  it("offers a new name", () => {
    expect(canCreateTag("Blue", [tag("Blue dress")], [])).toBe(true);
  });

  it("doesn't offer a name or alias that exists", () => {
    expect(canCreateTag("blue", [tag("Blue")], [])).toBe(false);
    expect(canCreateTag("azure", [tag("Blue", false, ["Azure"])], [])).toBe(
      false
    );
    expect(canCreateTag(" ", [], [])).toBe(false);
  });

  it("doesn't offer the start of a tag that's already chosen", () => {
    const chosen = [tag("Blonde", false, ["Fair hair"])];
    expect(canCreateTag("blo", [], chosen)).toBe(false);
    expect(canCreateTag("fair", [], chosen)).toBe(false);
    // not its start
    expect(canCreateTag("blondes", [], chosen)).toBe(true);
    expect(canCreateTag("hair", [], chosen)).toBe(true);
  });
});
