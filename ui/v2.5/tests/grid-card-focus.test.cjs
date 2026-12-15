const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const scss = require("postcss-scss");

const styles = scss.parse(
  fs.readFileSync(
    path.join(__dirname, "../src/components/Shared/styles.scss"),
    "utf8"
  )
);

test("keyboard focus reveals the checkbox and heart without hovering", () => {
  for (const control of [".card-check", ".favorite-button"]) {
    let focus;
    styles.walkRules((rule) => {
      if (rule.selectors.some((s) => s.endsWith(`${control}:focus-visible`))) {
        focus = rule;
      }
    });
    assert.ok(focus, control);
    assert.ok(focus.nodes.some((d) => d.prop === "opacity" && d.value === "1"));
    assert.ok(
      focus.nodes.some((d) => d.prop === "outline" && d.value.includes("solid"))
    );
  }
});

test("an unselected favorite stays visible on touch screens", () => {
  let opacity;
  styles.walkAtRules("media", (media) => {
    if (!media.params.includes("(pointer: coarse)")) return;
    media.walkRules(/\.favorite-button\.not-favorite/, (rule) => {
      if (rule.selector.includes(":hover")) return;
      rule.walkDecls("opacity", (d) => {
        opacity = Number(d.value);
      });
    });
  });
  assert.ok(opacity > 0 && opacity < 1);
});

test("a mouse can still highlight a favorite on a touch-capable card", () => {
  let hovered;
  styles.walkAtRules("media", (media) => {
    if (!media.params.includes("(pointer: coarse)")) return;
    media.walkRules(/&:hover .*\.favorite-button\.not-favorite/, (rule) => {
      rule.walkDecls("opacity", (d) => {
        hovered = d.value;
      });
    });
  });
  assert.equal(hovered, "1");
});
