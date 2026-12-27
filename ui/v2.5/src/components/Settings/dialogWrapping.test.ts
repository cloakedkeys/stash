import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const styles = readFileSync(new URL("./styles.scss", import.meta.url), "utf8");

it("wraps a selected directory inside its label beside the remove button", () => {
  const dialog = readFileSync(
    new URL("./Tasks/DirectorySelectionDialog.tsx", import.meta.url),
    "utf8"
  );
  expect(dialog).toMatch(
    /<Form\.Label[^>]*className="selected-directory-path"/
  );
  expect(styles).toMatch(
    /\.selected-directory-path \{[^}]*overflow-wrap: anywhere;/
  );
});

it("lets either scraper pattern wrap even when it has no spaces", () => {
  const side = styles.match(/\.scraper-conflict-side \{(.*?)\n\}/s)?.[1];
  expect(side).toContain("min-width: 0;");
  expect(side).toMatch(/code \{[^}]*overflow-wrap: anywhere;/);
});

it("stacks the two scraper choices on a phone", () => {
  expect(styles).toMatch(
    /\.scraper-conflict-sides \{[^}]*media-breakpoint-down\(xs\) \{[^}]*flex-direction: column;/
  );
  expect(styles).toMatch(
    /\.scraper-conflict-side \{[^}]*media-breakpoint-down\(xs\) \{[^}]*flex: auto;/
  );
});
