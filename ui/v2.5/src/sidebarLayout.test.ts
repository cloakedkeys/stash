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
  expect(sidebar).toContain("bottom: env(safe-area-inset-bottom);");
  expect(sidebar).toMatch(
    /\.sidebar-toggle-button \{[^}]*top: calc\(\$navbar-height \+ env\(safe-area-inset-top\)/
  );
});

it("reserves the bottom navigation only on extra-small portrait screens", () => {
  expect(sidebar).toMatch(
    /media-breakpoint-down\(xs\)\s*\{\s*@media \(orientation: portrait\)\s*\{\s*\.sidebar\s*\{[^}]*bottom: calc\(\$navbar-height \+ env\(safe-area-inset-bottom\)\);\s*margin-top: env\(safe-area-inset-top\);/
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
  expect(detail).toMatch(
    /\.sidebar-pane:not\(\.hide-sidebar\) \.sidebar \{[^}]*\sheight: 100vh;/
  );
  expect(detail).toContain("@media (max-width: 576px)");
  expect(detail).toContain("media-breakpoint-down(xs)");
});

it("keeps the detail header, pane and toggle aligned below a cutout", () => {
  const index = readFileSync(new URL("./index.scss", import.meta.url), "utf8");
  expect(index).toMatch(
    /\.sticky\.detail-header \{[^}]*top: calc\(\$navbar-height \+ env\(safe-area-inset-top\)\);/
  );
  expect(styles).toContain("@media (min-width: 576.02px)");
  const offset =
    "top: calc($sticky-detail-header-height + $navbar-height + env(safe-area-inset-top))";
  expect(styles.split(offset)).toHaveLength(3);
});
