import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

function stickyRule(file: string, selector: string) {
  const css = readFileSync(new URL(file, import.meta.url), "utf8");
  const start = css.indexOf(selector);
  expect(start).toBeGreaterThanOrEqual(0);
  return css.slice(start, css.indexOf("\n}", start));
}

it("keeps edit and selection actions below top navigation in landscape", () => {
  const edit = stickyRule(
    "./components/Scenes/styles.scss",
    ".edit-buttons-container {"
  );
  const selection = stickyRule(
    "./components/List/styles.scss",
    ".item-list-container .filtered-list-toolbar.has-selection {"
  );
  for (const rule of [edit, selection]) {
    expect(rule).toContain(
      "top: calc($navbar-height + env(safe-area-inset-top))"
    );
    expect(rule).toMatch(
      /media-breakpoint-down\(xs\)\s*\{\s*@media \(orientation: portrait\)\s*\{\s*top: env\(safe-area-inset-top\)/
    );
  }
});
