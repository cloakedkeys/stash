import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const styles = readFileSync(new URL("./styles.scss", import.meta.url), "utf8");
const start = styles.indexOf(".logs {");
const logs = styles.slice(start, styles.indexOf("\n}", start));

it("keeps timestamps inside the log pane despite Bootstrap's row gutters", () => {
  expect(logs).toMatch(/> \.row \{[^}]*margin-inline: 0;/);
});

it("wraps long filenames without collapsing spaces or line breaks", () => {
  expect(logs).toContain("white-space: pre-wrap;");
  expect(logs).toMatch(/\.col \{[^}]*overflow-wrap: anywhere;/);
});

it("gives the message its own full row on phones", () => {
  expect(logs).toMatch(
    /\.col \{[^}]*media-breakpoint-down\(xs\) \{[^}]*flex-basis: 100%;/
  );
});
