import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const styles = readFileSync(
  new URL("./lightbox.scss", import.meta.url),
  "utf8"
);
const header = styles.slice(
  styles.indexOf("&-header {"),
  styles.indexOf("&-footer {")
);

describe("lightbox header on narrow screens", () => {
  it("lets a long chapter name shrink beside the controls", () => {
    const indicator = header.slice(
      header.indexOf("&-indicator {"),
      header.indexOf("&-options {")
    );
    expect(indicator).toContain("min-width: 0;");
    expect(indicator).toContain("overflow: hidden;");
    expect(indicator).toContain("text-overflow: ellipsis;");
    expect(indicator).toContain("white-space: nowrap;");
  });

  it("makes room for another row instead of pushing Close off screen", () => {
    expect(header).not.toContain("margin-left: 100px;");
    expect(header).toContain(
      "min-height: calc(4rem + env(safe-area-inset-top));"
    );
    expect(header).toMatch(
      /@include media-breakpoint-down\(xs\)\s*\{\s*flex-wrap: wrap;/
    );
    const phone = header
      .split("@include media-breakpoint-down(xs) {")[1]
      ?.split("\n    }")[0];
    const actions = phone?.match(/&-right \{([^}]*)\}/)?.[1];
    expect(actions).toContain("flex-wrap: wrap;");
    expect(actions).toContain("flex: 0 1 auto;");
    expect(actions).toContain("margin-left: auto;");
  });
});
