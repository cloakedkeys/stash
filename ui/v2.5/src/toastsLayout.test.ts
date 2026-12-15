import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const css = readFileSync(new URL("./index.scss", import.meta.url), "utf8");
const rules = css.slice(
  css.indexOf(".toast-container {"),
  css.indexOf(".image-input {")
);

it("fits a notification between the phone's safe areas", () => {
  expect(rules).not.toMatch(/(?:^|\s)width: 350px;|margin-left: -175px;/);
  expect(rules).toMatch(/left: calc\([^;]*safe-area-inset-left/);
  expect(rules).toMatch(/right: calc\([^;]*safe-area-inset-right/);
});

it("wraps an unbroken message while preserving both buttons", () => {
  expect(rules).toMatch(
    /> span \{[^}]*min-width: 0;[^}]*overflow-wrap: anywhere;/
  );
  expect(rules).toMatch(
    /\.close,\s*\.expand-error-button \{[^}]*flex-shrink: 0;/
  );
});

it("keeps the desktop slide-out offset off narrow screens", () => {
  expect(rules).toMatch(
    /media-breakpoint-up\(sm\)\s*\{\s*&\.hidden \{\s*right: -350px/
  );
  expect(rules).toContain("transform: translateX(-100vw);");
});

it("keeps Bootstrap row gutters off the toast container", () => {
  const toast = readFileSync(
    new URL("./hooks/Toast.tsx", import.meta.url),
    "utf8"
  );
  const classes = toast.match(
    /className=\{cx\("([^"]*\btoast-container\b[^"]*)"/
  )?.[1];
  expect(classes).toBeDefined();
  expect(classes?.split(/\s+/)).not.toContain("row");
});
