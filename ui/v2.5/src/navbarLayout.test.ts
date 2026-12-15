import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

it("lets every collapsed navigation menu scroll within the visible screen", () => {
  const css = readFileSync(new URL("./index.scss", import.meta.url), "utf8");
  const start = css.indexOf(".navbar-collapse {");
  const menu = css.slice(start, css.indexOf(".navbar-nav {", start));
  expect(menu).toContain("media-breakpoint-down(lg)");
  expect(menu).toMatch(/max-height: calc\(100dvh[^;]+safe-area-inset-bottom/);
  expect(menu).toMatch(/&:not\(\.collapsing\) \{\s*overflow-y: auto;/);
  expect(menu).not.toContain("orientation:");
});
