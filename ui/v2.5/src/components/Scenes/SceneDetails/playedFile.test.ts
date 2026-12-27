import { expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { sceneWithFile } from "./playedFile";

vi.mock("src/components/ScenePlayer/util", () => ({
  getPlayerPosition: () => 0,
}));

const scene = {
  id: "1",
  title: "Title",
  files: [{ id: "a" }, { id: "b" }, { id: "c" }],
  sceneStreams: [{ url: "primary" }],
  captions: [{ language_code: "en" }],
  paths: { screenshot: "cover", vtt: "vtt", sprite: "sprite", caption: "c" },
} as unknown as GQL.SceneDataFragment;

it("plays another file without what belongs to the primary one", () => {
  const streams = [{ url: "b" }] as GQL.SceneDataFragment["sceneStreams"];
  const ret = sceneWithFile(scene, "b", streams);
  expect(ret.files.map((f) => f.id)).toEqual(["b", "a", "c"]);
  expect(ret.sceneStreams).toBe(streams);
  expect(ret.captions).toEqual([]);
  expect(ret.paths).toEqual({
    screenshot: "cover",
    vtt: null,
    sprite: null,
    caption: null,
  });
  expect(ret.title).toBe("Title");
  // the scene of the page stays as it is
  expect(scene.files[0].id).toBe("a");
});

it("doesn't change a scene without this file", () => {
  expect(sceneWithFile(scene, "x", [])).toBe(scene);
});
