import { readFileSync } from "node:fs";
import { parse } from "postcss-scss";
import { expect, it } from "vitest";

function stickyRule(file: string, selector: string) {
  const css = parse(readFileSync(new URL(file, import.meta.url), "utf8"));
  const offsets: Record<string, string> = {};
  css.walkRules(selector, (rule) => {
    rule.walkDecls("top", (declaration) => {
      const scope: string[] = [];
      for (let p = declaration.parent; p && p.type !== "root"; p = p.parent) {
        if (p.type === "atrule") scope.unshift(p.params);
      }
      offsets[scope.join(" / ")] = declaration.value;
    });
  });
  return offsets;
}

const navigation = "calc($navbar-height + env(safe-area-inset-top))";
const portrait = "media-breakpoint-down(xs) / (orientation: portrait)";

it("offsets scene actions only on screens where the page scrolls", () => {
  const edit = stickyRule(
    "./components/Scenes/styles.scss",
    ".edit-buttons-container"
  );
  expect(edit[""]).toBe("0");
  expect(edit["media-breakpoint-down(lg)"]).toBe(navigation);
  expect(edit[portrait]).toBe("env(safe-area-inset-top)");
});

it("keeps selection actions clear of navigation and the visible detail header", () => {
  const file = "./components/List/styles.scss";
  const selection = stickyRule(
    file,
    ".item-list-container .filtered-list-toolbar.has-selection"
  );
  expect(selection[""]).toBe(navigation);
  expect(selection[portrait]).toBe("env(safe-area-inset-top)");
  const detail = stickyRule(
    file,
    ".detail-body .filtered-list-toolbar.has-selection"
  );
  expect(detail["(min-width: 576.02px)"]).toBe(
    "calc($sticky-detail-header-height + $navbar-height + env(safe-area-inset-top))"
  );
});
