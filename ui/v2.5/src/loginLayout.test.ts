import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const css = readFileSync(
  new URL("../../login/login.css", import.meta.url),
  "utf8"
);

it("lets a short login page grow and scroll past the viewport", () => {
  expect(css).not.toMatch(/overflow(-y)?:\s*(hidden|clip)/);
  expect(css).toMatch(/\.dialog\s*\{[^}]*min-height:\s*100dvh/);
  // A percentage top margin is based on width, even in landscape.
  expect(css).not.toMatch(/\.dialog\s*\{[^}]*margin-top:\s*\d+%/);
});

it("does not force a fixed viewport height on the dialog", () => {
  expect(css).not.toMatch(/\.dialog\s*\{[^}]*\sheight:\s*100d?vh/);
});
