import { describe, expect, it } from "vitest";
import {
  imageKindSuggestions,
  normalizeImageKind,
  performerImageKinds,
} from "./imageKind";

describe("normalizeImageKind", () => {
  it("trims and lower-cases like the server", () => {
    expect(normalizeImageKind("  Full Body ")).toBe("full body");
    expect(normalizeImageKind("wide_banner-2")).toBe("wide_banner-2");
    expect(normalizeImageKind("Visage")).toBe("visage");
    expect(normalizeImageKind("顔")).toBe("顔");
    expect(normalizeImageKind("a".repeat(32))).toBe("a".repeat(32));
  });

  it("gives empty for none", () => {
    expect(normalizeImageKind("")).toBe("");
    expect(normalizeImageKind("   ")).toBe("");
  });

  it("refuses what the server refuses", () => {
    expect(normalizeImageKind("a".repeat(33))).toBeUndefined();
    expect(normalizeImageKind("face!")).toBeUndefined();
    expect(normalizeImageKind("a/b")).toBeUndefined();
    expect(normalizeImageKind("tab\there")).toBeUndefined();
  });
});

describe("imageKindSuggestions", () => {
  it("puts the usual kinds first, then others in use, once each", () => {
    expect(
      imageKindSuggestions(performerImageKinds, ["back", "tattoo", "face"])
    ).toEqual(["face", "front", "back", "full body", "tattoo"]);
  });
});
