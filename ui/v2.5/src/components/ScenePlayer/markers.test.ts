import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import MarkersPlugin from "./markers";

describe("scene marker tooltips", () => {
  it.each([15, 480, 945])("stays inside the timeline at x = %i", (clientX) => {
    const bar = { left: 15, width: 930 };
    const style = { left: "", transform: "" };
    const markerTooltip = {
      style,
      clientWidth: 160,
      parentElement: { getBoundingClientRect: () => bar },
    };
    const plugin = Object.assign(Object.create(MarkersPlugin.prototype), {
      markerTooltip,
      layerHeight: 9,
    });
    plugin.showMarkerTooltip("Marker", clientX);

    // The tooltip can grow after mouseenter as the seek bar's font scales up.
    for (const width of [160, 260, bar.width]) {
      const anchor = bar.left + (parseFloat(style.left) / 100) * bar.width;
      const shift =
        parseFloat(style.transform.slice("translateX(".length)) / 100;
      const left = anchor + shift * width;
      expect(left).toBeGreaterThanOrEqual(bar.left);
      expect(left + width).toBeLessThanOrEqual(bar.left + bar.width);
      expect(left).toBeLessThanOrEqual(clientX);
      expect(left + width).toBeGreaterThanOrEqual(clientX);
    }
  });

  it("wraps a long unbroken title inside the timeline", () => {
    const styles = readFileSync(
      new URL("./styles.scss", import.meta.url),
      "utf8"
    );
    const tooltip = styles.match(/\.vjs-marker-tooltip \{([^}]*)\}/)?.[1];
    expect(tooltip).toContain("max-width: 100%;");
    expect(tooltip).toContain("overflow-wrap: anywhere;");
    expect(tooltip).toContain("white-space: normal;");
  });
});
