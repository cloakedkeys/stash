import { describe, expect, it } from "vitest";
import { getMarkerLoop } from "./marker-loop";

describe("getMarkerLoop", () => {
  const on = { loopMarkers: true, showAbLoopControls: true };

  it("loops a marker with an end time", () => {
    expect(getMarkerLoop(10, 20, on)).toEqual({
      start: 10,
      end: 20,
      enabled: true,
    });
    expect(getMarkerLoop(0, 5, on)).toEqual({
      start: 0,
      end: 5,
      enabled: true,
    });
  });

  it("does nothing unless it's turned on", () => {
    expect(getMarkerLoop(10, 20, undefined)).toBeUndefined();
    expect(getMarkerLoop(10, 20, { showAbLoopControls: true })).toBeUndefined();
  });

  it("does nothing without the controls to stop it", () => {
    expect(getMarkerLoop(10, 20, { loopMarkers: true })).toBeUndefined();
  });

  it("does nothing for a marker without a length", () => {
    expect(getMarkerLoop(10, null, on)).toBeUndefined();
    expect(getMarkerLoop(10, 10, on)).toBeUndefined();
    expect(getMarkerLoop(10, 5, on)).toBeUndefined();
  });
});
