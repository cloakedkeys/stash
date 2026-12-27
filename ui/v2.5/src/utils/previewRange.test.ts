import { expect, it } from "vitest";
import { markerPreviewRange, restartTime } from "./previewRange";

const scene = { paths: { stream: "/scene/1/stream" } };
const src = scene.paths.stream;

it("plays the scene from the marker to its end", () => {
  expect(markerPreviewRange({ seconds: 5, end_seconds: 9, scene })).toEqual({
    src,
    start: 5,
    end: 9,
  });
  expect(markerPreviewRange({ seconds: 5, scene })).toEqual({
    src,
    start: 5,
    end: 25,
  });
});

it("doesn't play scenes that would have to be converted", () => {
  expect(
    markerPreviewRange({ seconds: 5, scene: { ...scene, start_time: 60 } })
  ).toBeUndefined();
  expect(markerPreviewRange({ seconds: 5, scene: {} })).toBeUndefined();
});

it("starts over at the end, and after the end of the video", () => {
  const range = { src, start: 5, end: 9 };
  expect(restartTime(range, { currentTime: 5 })).toBeUndefined();
  expect(restartTime(range, { currentTime: 4.9 })).toBeUndefined();
  expect(restartTime(range, { currentTime: 8.9 })).toBeUndefined();
  expect(restartTime(range, { currentTime: 9 })).toBe(5);
  expect(restartTime(range, { currentTime: 0 })).toBe(5);
});
