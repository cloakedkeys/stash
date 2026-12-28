const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");
const ts = require("typescript");

const source = fs.readFileSync(
  path.join(__dirname, "../src/hooks/Lightbox/LightboxImage.tsx"),
  "utf8"
);
const ast = ts.createSourceFile(
  "LightboxImage.tsx",
  source,
  ts.ScriptTarget.Latest
);
let pointerCancel;
const handlers = new Set([
  "onPointerDown",
  "onPointerUp",
  "getScrollMode",
  "onContainerScroll",
  "onLeftScroll",
  "onRightScroll",
  "onImageScrollPanY",
  "onImageScroll",
  "onTouchStart",
  "onTouchMove",
  "onTouchEnd",
]);
const snippets = [];
const layoutEffects = [];
let touchStartProp;
function visit(node) {
  if (ts.isJsxAttribute(node) && node.name.getText(ast) === "onTouchStart") {
    const prop = node.initializer.expression.getText(ast);
    touchStartProp = ts.transpileModule(`(${prop})`, {}).outputText;
  }
  if (
    ts.isCallExpression(node) &&
    node.expression.getText(ast) === "useLayoutEffect" &&
    /viewKey\.current|resetPositionRef\.current/.test(
      node.arguments[0].getText(ast)
    )
  ) {
    const callback = node.arguments[0].getText(ast);
    layoutEffects.push(ts.transpileModule(`(${callback})`, {}).outputText);
  }
  if (ts.isFunctionDeclaration(node) && handlers.has(node.name?.text)) {
    snippets.push(node.getText(ast));
  }
  if (ts.isVariableStatement(node)) {
    const name = node.declarationList.declarations[0].name.getText(ast);
    if (
      name.startsWith("SCROLL_") ||
      name.startsWith("ZOOM_") ||
      name.startsWith("SWIPE_") ||
      ["TAP_MAX_MOVE", "PANNABLE_EPSILON", "AXIS_LOCK_THRESHOLD"].includes(name)
    ) {
      snippets.push(node.getText(ast));
    }
  }
  if (ts.isJsxAttribute(node) && node.name.getText(ast) === "onPointerCancel") {
    pointerCancel = node.initializer.expression.getText(ast);
  }
  ts.forEachChild(node, visit);
}
visit(ast);
// Execute the real wheel and touch handlers with their closure state supplied by the
// fixture. No browser is needed, and production code stays in place.
const compiled = ts.transpileModule(snippets.join("\n"), {}).outputText;

function setup(overrides = {}) {
  const calls = { left: 0, right: 0, zoom: [], stopped: 0 };
  const state = {
    current: true,
    zoom: 1,
    defaultZoom: 1,
    positionY: 0,
    minMaxY: () => [-300, 0],
    scrollMode: "PAN_Y",
    scrollToChangeImage: true,
    scrollAttemptsBeforeChange: 2,
    scrollAttempts: { current: 0 },
    firstScroll: { current: null },
    inScrollGroup: { current: false },
    GQL: { ImageLightboxScrollMode: { PanY: "PAN_Y", Zoom: "ZOOM" } },
    onLeft: () => calls.left++,
    onRight: () => calls.right++,
    setZoom: (v) => calls.zoom.push(v),
    debouncedScrollReset() {},
    ...overrides,
  };
  state.setPositionY = (v) => {
    state.positionY = v;
  };
  vm.createContext(state);
  vm.runInContext(compiled, state);
  return {
    state,
    calls,
    wheel(deltaY, extra = {}, container = false) {
      const event = {
        deltaY,
        shiftKey: false,
        stopPropagation: () => calls.stopped++,
        ...extra,
      };
      if (container) state.onContainerScroll(event);
      else state.onImageScroll(event);
    },
  };
}

test("a cancelled pointer doesn't turn the next touch into a pinch", () => {
  const { state } = setup({
    pointerCache: { current: [] },
    pinch: { current: null },
    pinching: false,
    setPinching(value) {
      state.pinching = value;
    },
  });
  const cancel = pointerCancel && vm.runInContext(pointerCancel, state);
  state.onPointerDown({ pointerId: 1 });
  cancel?.({ pointerId: 1 });
  state.onPointerDown({ pointerId: 2 });
  assert.equal(state.pinching, false);

  state.onPointerDown({ pointerId: 3 });
  assert.equal(state.pinching, true);
  cancel({ pointerId: 3 });
  assert.equal(state.pinching, false);
  assert.equal(state.pointerCache.current[0].pointerId, 2);
  state.onPointerUp({ pointerId: 2 });
  assert.equal(state.pointerCache.current.length, 0);
});

for (const delta of [8, 120]) {
  for (const [edge, positionY, direction] of [
    ["top", 0, -1],
    ["bottom", -300, 1],
  ]) {
    test("disabled navigation stays at " + edge + ", delta " + delta, () => {
      const { state, calls, wheel } = setup({
        scrollToChangeImage: false,
        positionY,
      });
      for (let i = 0; i < 6; i++) wheel(direction * delta);
      assert.equal(calls.left, 0);
      assert.equal(calls.right, 0);
      assert.equal(state.positionY, positionY);
      assert.equal(state.scrollAttempts.current, 0);
      assert.equal(calls.stopped, 6);
    });

    test("enabled navigation preserves " + edge + ", delta " + delta, () => {
      const { calls, wheel } = setup({ positionY });
      for (let i = 0; i < 3; i++) wheel(direction * delta);
      assert.equal(direction < 0 ? calls.left : calls.right, 1);
      assert.equal(direction < 0 ? calls.right : calls.left, 0);
    });
  }

  for (const direction of [-1, 1]) {
    test(
      "disabled navigation keeps a fitting image, delta " + direction * delta,
      () => {
        const { state, calls, wheel } = setup({
          scrollToChangeImage: false,
          minMaxY: () => [0, 0],
        });
        for (let i = 0; i < 6; i++) wheel(direction * delta);
        assert.equal(calls.left, 0);
        assert.equal(calls.right, 0);
        assert.equal(state.positionY, 0);
      }
    );

    test(
      "enabled navigation changes a fitting image, delta " + direction * delta,
      () => {
        const { calls, wheel } = setup({ minMaxY: () => [0, 0] });
        wheel(direction * delta);
        assert.equal(direction < 0 ? calls.left : calls.right, 1);
      }
    );
  }

  test("disabled navigation still pans and clamps, delta " + delta, () => {
    const { state, calls, wheel } = setup({
      scrollToChangeImage: false,
      positionY: -150,
    });
    wheel(delta);
    assert.equal(state.positionY, delta === 8 ? -154 : -225);
    for (let i = 0; i < 100; i++) wheel(delta);
    assert.equal(state.positionY, -300);
    for (let i = 0; i < 100; i++) wheel(-delta);
    assert.equal(state.positionY, 0);
    assert.equal(calls.left + calls.right, 0);
  });
}

test("disabled navigation also applies over the container", () => {
  const { state, calls, wheel } = setup({ scrollToChangeImage: false });
  for (let i = 0; i < 6; i++) wheel(-120, {}, true);
  assert.equal(calls.left + calls.right, 0);
  assert.equal(state.positionY, 0);
});

test("shift-to-Pan Y respects the option", () => {
  const { calls, wheel } = setup({
    scrollMode: "ZOOM",
    scrollToChangeImage: false,
  });
  for (let i = 0; i < 6; i++) wheel(-120, { shiftKey: true });
  assert.equal(calls.left + calls.right, 0);
  assert.deepEqual(calls.zoom, []);
});

test("Zoom and shift-to-Zoom are unchanged", () => {
  for (const scrollToChangeImage of [false, true]) {
    for (const delta of [8, 120]) {
      for (const scrollMode of ["ZOOM", "PAN_Y"]) {
        const { calls, wheel } = setup({ scrollMode, scrollToChangeImage });
        wheel(delta, { shiftKey: scrollMode === "PAN_Y" });
        assert.equal(calls.left + calls.right, 0);
        assert.equal(calls.zoom[0], delta === 8 ? 1 - delta / 700 : 1 / 1.1);
      }
    }
  }
});

test("infinite scrolling still waits for a new scroll group", () => {
  const { calls, wheel } = setup({ inScrollGroup: { current: true } });
  wheel(-8);
  assert.equal(calls.left, 0);
  wheel(-3);
  wheel(-8);
  assert.equal(calls.left, 1);
});

function setupLayout(displayMode = "FIT_XY") {
  // React doesn't expose state updates to other effects in the same render.
  let nextZoom = 0.25;
  const { state } = setup({
    ready: true,
    src: "photo",
    imageWidth: 3200,
    imageHeight: 2400,
    boxWidth: 800,
    boxHeight: 600,
    displayMode,
    resetPosition: false,
    resetPositionRef: { current: false },
    scaleUp: false,
    alignBottom: false,
    defaultZoom: 0.25,
    viewKey: { current: "" },
    prevBox: { current: { w: 0, h: 0 } },
    calculateDefaultZoom: () => state.boxWidth / state.imageWidth,
    calculateInitialPosition: (scale) => [
      0,
      displayMode === "FIT_X" ? state.minMaxY(scale)[1] : 0,
    ],
    setDefaultZoom: (v) => {
      nextZoom = v;
    },
    setPositionX: (v) => {
      state.positionX = v;
    },
    minMaxX: (scale) => bounds(state.imageWidth, state.boxWidth, scale),
    minMaxY: (scale) => bounds(state.imageHeight, state.boxHeight, scale),
  });

  function bounds(length, viewport, scale) {
    const limit = (length * scale - viewport) / 2;
    return limit > 0 ? [-limit, limit] : [0, 0];
  }
  const effects = layoutEffects.map((effect) => vm.runInContext(effect, state));
  function update() {
    for (const effect of effects) effect();
    state.defaultZoom = nextZoom;
  }
  update();
  return { state, update };
}

test("zooming out from a panned corner keeps the image in the viewport", () => {
  const { state, update } = setupLayout();
  state.zoom = 4;
  state.positionX = 1200;
  state.positionY = -900;
  update();
  assert.deepEqual([state.positionX, state.positionY], [1200, -900]);

  state.zoom = 2;
  update();
  assert.deepEqual([state.positionX, state.positionY], [400, -300]);
  state.zoom = 1;
  update();
  assert.deepEqual([state.positionX, state.positionY], [0, 0]);
});

test("resetting fit-width after a zoomed resize aligns to the new top edge", () => {
  const { state, update } = setupLayout("FIT_X");
  state.zoom = 3;
  state.boxWidth = 1600;
  update();
  assert.equal(state.defaultZoom, 0.25);

  state.zoom = 1;
  state.resetPosition = true;
  update();
  update();
  assert.equal(state.defaultZoom, 0.5);
  assert.equal(state.positionY, 300);
});

test("zooming below the fit size recenters both axes", () => {
  const { state, update } = setupLayout();
  state.positionX = 45;
  state.positionY = -30;
  state.zoom = 0.5;
  update();
  assert.deepEqual([state.positionX, state.positionY], [0, 0]);
});

test("a video waiting for playback accepts swipes but leaves taps and scrubbing to the browser", () => {
  const { state, calls } = setup({
    waitingForVideo: true,
    moving: false,
    navigationEnabled: true,
    imageWidth: 0,
    imageHeight: 0,
    boxWidth: 320,
    boxHeight: 480,
    pointerCache: { current: [] },
    touchStart: { current: null },
    lastTouchEnd: { current: 0 },
    gestureAxis: { current: "none" },
    startPoints: { current: [0, 0] },
    setMoving: (v) => {
      state.moving = v;
    },
    handleTap: () => assert.fail("a native tap should not zoom the slide"),
  });
  const startTouch = vm.runInContext(touchStartProp, state);
  function touch(y, dx, type = "touchend") {
    const start = { pageX: 160, pageY: y, clientY: y };
    const end = { ...start, pageX: 160 + dx };
    startTouch?.({
      currentTarget: {
        getBoundingClientRect: () => ({ bottom: 315, height: 150 }),
      },
      touches: [start],
      timeStamp: 1000,
      preventDefault: () =>
        assert.fail("native controls must receive the gesture"),
    });
    state.onTouchMove({ touches: [end] });
    state.onTouchEnd({ type, changedTouches: [end], timeStamp: 1200 });
  }

  touch(240, 0);
  touch(300, 100);
  touch(240, 100, "touchcancel");
  assert.equal(calls.left + calls.right, 0);
  touch(240, -100);
  // Metadata has arrived, but the browser still blocks autoplay.
  state.imageWidth = 640;
  state.imageHeight = 480;
  touch(240, 100);
  assert.equal(calls.left, 1);
  assert.equal(calls.right, 1);
});
