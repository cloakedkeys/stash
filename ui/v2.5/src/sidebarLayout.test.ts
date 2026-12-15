import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const styles = readFileSync(
  new URL("./components/Shared/styles.scss", import.meta.url),
  "utf8"
);
const sidebar = styles.slice(
  styles.indexOf(".sidebar-pane {"),
  styles.indexOf(".sidebar-toolbar {")
);

it("keeps the sidebar and toggle below top navigation in landscape", () => {
  expect(sidebar).toContain(
    "margin-top: calc($navbar-height + env(safe-area-inset-top))"
  );
  expect(sidebar).toMatch(
    /\.sidebar-toggle-button \{[^}]*top: calc\(\$navbar-height \+ env\(safe-area-inset-top\)/
  );
});

it("reserves the bottom navigation only on extra-small portrait screens", () => {
  expect(sidebar).toMatch(
    /media-breakpoint-down\(xs\)\s*\{\s*@media \(orientation: portrait\)\s*\{\s*\.sidebar\s*\{[^}]*bottom: calc\(\$navbar-height \+ env\(safe-area-inset-bottom\)\);\s*margin-top: 0;/
  );
});

it("also offsets the sticky sidebar on a detail page", () => {
  const detail = styles.slice(
    styles.indexOf(".detail-body .sidebar-toggle-button-container")
  );
  expect(detail).toMatch(
    /\.sidebar-pane,\s*\.sidebar \{\s*top: calc\(\$navbar-height \+ env\(safe-area-inset-top\)/
  );
  expect(detail).toContain("max-height: calc(100dvh - $navbar-height");
});
