import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { mediaDimensions, panBounds } from "./lightboxSizing";

describe("lightbox image sizing", () => {
  it("centers a large image without allowing theme size limits to shift it", () => {
    const styles = readFileSync(
      new URL("./lightbox.scss", import.meta.url),
      "utf8"
    );
    const slide = styles.slice(
      styles.indexOf("&-image {"),
      styles.indexOf("&-navzone {")
    );
    expect(slide).toContain("align-items: center;");
    expect(slide).toContain("justify-content: center;");
    expect(slide).toContain("flex-shrink: 0;");
    expect(slide).toContain("max-width: none;");
    expect(slide).toContain("max-height: none;");
  });

  it("measures the loaded media when metadata has the wrong orientation or is missing", () => {
    const decoded = { width: 1200, height: 800 };
    expect(mediaDimensions({ width: 4000, height: 6000 }, decoded)).toEqual(
      decoded
    );
    expect(mediaDimensions({ width: 0, height: 0 }, decoded)).toEqual(decoded);
  });

  it("preserves the original size for a downsampled image with the expected aspect ratio", () => {
    const original = { width: 8000, height: 6000 };
    expect(mediaDimensions(original, { width: 400, height: 300 })).toEqual(
      original
    );
  });

  it("allows panning only over the scaled overflow, equally on both sides", () => {
    expect(panBounds(6000, 900, 0.15)).toEqual([0, 0]);
    expect(panBounds(6000, 900, 0.25)).toEqual([-300, 300]);
    expect(panBounds(300, 900, 1)).toEqual([0, 0]);
  });
});
