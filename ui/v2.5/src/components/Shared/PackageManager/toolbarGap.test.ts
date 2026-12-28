import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// There's no browser in these tests, so this checks the rule; the browser
// check is described in the PR (#1948).
const styles = readFileSync(new URL("./styles.scss", import.meta.url), "utf8");
const toolbar = styles.slice(styles.indexOf("\n  .package-manager-toolbar {"));

describe("Available packages toolbar on a phone", () => {
  it("hides the spacer, so the wrapped buttons have even gaps", () => {
    expect(toolbar).toMatch(
      /@include media-breakpoint-down\(xs\) \{\s*> \.flex-grow-1 \{\s*display: none;/
    );
  });
});

describe("Installed packages toolbar", () => {
  it("lets actions wrap before the filter field collapses", () => {
    // Both package lists use this toolbar. The available list alone used to wrap.
    expect(toolbar).toMatch(
      /^\n {2}\.package-manager-toolbar \{[^}]*flex-wrap: wrap;/
    );
  });
});
