import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const css = readFileSync(new URL("./index.scss", import.meta.url), "utf8");

it("keeps the desktop utilities outside the scrolling list of page links", () => {
  expect(css).toMatch(
    /\.navbar-collapse \{[^}]*container-type: inline-size;[^}]*min-width: 0;/
  );
  expect(css).toMatch(
    /\.navbar-nav \{[^}]*justify-content: flex-start;[^}]*overflow-x: auto;/
  );
});

it("compacts the page links according to the room left by the utility buttons", () => {
  expect(css).toMatch(/@container [^{]+\{\s*\.nav-link \{[^}]*padding: 0;/);
  expect(css).toMatch(
    /@container [^{]+\{\s*\.nav-menu-icon \{[^}]*display: none/
  );
});
