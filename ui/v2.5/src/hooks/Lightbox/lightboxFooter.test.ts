import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const styles = readFileSync(
  new URL("./lightbox.scss", import.meta.url),
  "utf8"
);
const footer = styles.slice(
  styles.indexOf("&-footer {"),
  styles.indexOf("&-display {")
);

describe("lightbox footer on narrow screens", () => {
  it("gives the empty column's space to the titles and keeps Delete visible", () => {
    expect(footer).toMatch(
      /&-right \{\s*@include media-breakpoint-down\(xs\)\s*\{\s*display: none;/
    );
    expect(footer).toMatch(/&-center \{[^}]*min-width: 0;/);
    expect(footer).toMatch(/\.delete-button \{[^}]*flex-shrink: 0;/);
  });

  it("keeps both title links to a single line", () => {
    const links = footer.match(
      /&\.image-link,\s*&\.image-gallery-link \{([^}]*)\}/
    )?.[1];
    expect(links).toContain("overflow: hidden;");
    expect(links).toContain("text-overflow: ellipsis;");
    expect(links).toContain("white-space: nowrap;");
  });
});
