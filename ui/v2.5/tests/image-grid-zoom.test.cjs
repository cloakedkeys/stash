const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const scss = require("postcss-scss");

test("portrait and landscape previews have a fixed height at every image grid zoom", () => {
  const styles = scss.parse(
    fs.readFileSync(path.join(__dirname, "../src/index.scss"), "utf8")
  );

  for (const [index, height] of [180, 240, 360, 480].entries()) {
    const zoom = styles.nodes.find(
      (rule) => rule.selector === `.zoom-${index}`
    );
    const preview = zoom.nodes.find((rule) =>
      rule.selectors?.includes(".image-card-preview")
    );
    const size = preview?.nodes.find((decl) => decl.prop === "height");
    assert.equal(size?.value, `${height}px`, `image grid zoom ${index}`);
  }
});
