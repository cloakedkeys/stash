import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { usePlayedFile } from "./playedFile";

// runs the hook as React would on each render, keeping its state, refs and
// memos by call order
const hooks = vi.hoisted(() => ({
  slots: [] as unknown[],
  next: 0,
  position: 0,
  // the streams of each file that have loaded
  loaded: new Set<string>(),
  // like Apollo, the same result object on each render
  results: new Map<string, unknown>(),
  // the streams of each file that failed to load
  failed: new Set<string>(),
}));

vi.mock("react", async (importOriginal) => {
  const slot = <T>(init: () => T): [T, number] => {
    const i = hooks.next++;
    if (!(i in hooks.slots)) hooks.slots[i] = init();
    return [hooks.slots[i] as T, i];
  };
  return {
    ...(await importOriginal<typeof import("react")>()),
    useState: <T>(initial: T) => {
      const [value, i] = slot(() => initial);
      return [value, (v: T) => (hooks.slots[i] = v)];
    },
    useRef: <T>(initial: T) => slot(() => ({ current: initial }))[0],
    useMemo: <T>(calculate: () => T, deps: unknown[]) => {
      const [memo] = slot<{ value?: T; deps?: unknown[] }>(() => ({}));
      if (!memo.deps || memo.deps.some((d, j) => d !== deps[j])) {
        memo.value = calculate();
        memo.deps = deps;
      }
      return memo.value as T;
    },
  };
});
vi.mock("src/components/ScenePlayer/util", () => ({
  getPlayerPosition: () => hooks.position,
}));
vi.mock("src/core/generated-graphql", async (importOriginal) => ({
  ...(await importOriginal<typeof import("src/core/generated-graphql")>()),
  useSceneFileStreamsQuery: ({
    skip,
    variables,
  }: {
    skip: boolean;
    variables: { file_id: string };
  }) => ({
    error:
      !skip && hooks.failed.has(variables.file_id)
        ? new Error("no streams")
        : undefined,
    data: (() => {
      const id = variables.file_id;
      if (skip || !hooks.loaded.has(id)) return undefined;
      if (!hooks.results.has(id)) {
        hooks.results.set(id, { sceneStreams: [{ url: id }] });
      }
      return hooks.results.get(id);
    })(),
  }),
}));

function makeScene() {
  return {
    id: "1",
    files: [{ id: "a" }, { id: "b" }, { id: "c" }],
    sceneStreams: [{ url: "a" }],
    captions: [],
    paths: { stream: "/scene/1/stream" },
  } as unknown as GQL.SceneDataFragment;
}

// one render of the page's hook, outside React
const playedFile = usePlayedFile;
function render(scene: GQL.SceneDataFragment) {
  hooks.next = 0;
  return playedFile(scene);
}

const streamOf = (s?: GQL.SceneDataFragment) => s?.sceneStreams[0].url;

describe("playing another file", () => {
  beforeEach(() => {
    hooks.slots = [];
    hooks.loaded = new Set();
    hooks.results = new Map();
    hooks.failed = new Set();
    hooks.position = 0;
  });

  it("starts the chosen file where the last one was, once loaded", () => {
    const scene = makeScene();
    hooks.position = 10;
    render(scene).playFile("b");
    // the main file plays on until the streams of b are there
    let ret = render(scene);
    expect(streamOf(ret.playerScene)).toBe("a");
    expect(ret.startTime).toBeUndefined();

    hooks.loaded.add("b");
    ret = render(scene);
    expect(streamOf(ret.playerScene)).toBe("b");
    expect(ret.startTime).toBe(10);
    // nothing changes on the next render
    const again = render(scene);
    expect(again.playerScene).toBe(ret.playerScene);
    expect(again.startTime).toBe(10);
  });

  it("doesn't load the main file between two other files", () => {
    const scene = makeScene();
    hooks.loaded.add("b");
    render(scene).playFile("b");
    const playingB = render(scene).playerScene;
    expect(streamOf(playingB)).toBe("b");

    hooks.position = 20;
    render(scene).playFile("c");
    const ret = render(scene);
    expect(ret.playerScene).toBe(playingB);
    expect(ret.playedFileID).toBe("c");

    hooks.loaded.add("c");
    const loaded = render(scene);
    expect(streamOf(loaded.playerScene)).toBe("c");
    expect(loaded.startTime).toBe(20);
  });

  it("plays the main file if the streams of the chosen one fail", () => {
    const scene = makeScene();
    hooks.loaded.add("b");
    render(scene).playFile("b");
    expect(streamOf(render(scene).playerScene)).toBe("b");

    hooks.failed.add("c");
    hooks.position = 40;
    render(scene).playFile("c");
    const ret = render(scene);
    expect(ret.playerScene).toBe(scene);
    expect(ret.startTime).toBe(40);
  });

  it("forgets the start time when the scene is loaded again", () => {
    hooks.loaded.add("b");
    hooks.position = 30;
    render(makeScene()).playFile("b");
    expect(render(makeScene()).startTime).toBe(30);

    // for example after an edit: the player starts as without a choice
    const reloaded = render(makeScene());
    expect(streamOf(reloaded.playerScene)).toBe("b");
    expect(reloaded.startTime).toBeUndefined();
  });
});
