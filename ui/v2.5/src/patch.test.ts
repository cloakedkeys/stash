import { beforeEach, describe, expect, it, vi } from "vitest";
import { after, before, instead, PatchFunction } from "./patch";
import { onPluginError } from "./pluginErrors";

const errors = vi.fn();
let count = 0;
let name = "";

function broken(): never {
  throw new Error("broken plugin");
}

beforeEach(() => {
  name = `target${count++}`;
  errors.mockReset();
  onPluginError(errors);
  vi.spyOn(console, "error").mockImplementation(() => {});
});

const double = () => PatchFunction(name, (n: number) => n * 2);

describe("patches that work", () => {
  it("runs before, instead and after in this order", () => {
    before(name, (n: number) => [n + 1]);
    instead(name, (n: number, next: (n: number) => number) => next(n) + 100);
    instead(name, (n: number, next: (n: number) => number) => next(n + 10));
    after(name, (n: number, result: number) => `${n}: ${result}`);
    // (1 + 1 + 10) * 2 + 100
    expect(double()(1)).toBe("2: 124");
    expect(errors).not.toHaveBeenCalled();
  });

  it("gives plugins the same next function each time", () => {
    const seen = new Set();
    instead(name, (n: number, next: () => void) => [seen.add(next), n]);
    instead(name, () => {});
    const fn = double();
    fn(1);
    fn(2);
    expect(seen.size).toBe(1);
    // unless there's another patch
    instead(name, () => {});
    fn(3);
    expect(seen.size).toBe(2);
  });
});

describe("broken patches", () => {
  it.each([
    ["before", () => before(name, broken)],
    ["before without arguments", () => before(name, () => undefined)],
    ["instead", () => instead(name, broken)],
    ["after", () => after(name, broken)],
  ])("skips a broken %s", (_, patch) => {
    patch();
    expect(double()(3)).toBe(6);
    expect(errors).toHaveBeenCalledTimes(1);
  });

  it("only skips the broken one", () => {
    instead(name, (n: number, next: (n: number) => number) => next(n) + 100);
    instead(name, broken);
    instead(name, (n: number, next: (n: number) => number) => next(n + 10));
    after(name, broken);
    after(name, (_: number, result: number) => result + 1000);
    expect(double()(1)).toBe(1122);
  });

  it("reports it once", () => {
    instead(name, broken);
    const fn = double();
    fn(1);
    fn(2);
    expect(errors).toHaveBeenCalledTimes(1);
    expect(errors.mock.calls[0][0]).toMatchObject({ target: name });
  });

  it("doesn't blame a plugin for an error of Stash, or run it again", () => {
    const own = vi.fn(() => {
      throw new Error("own error");
    });
    instead(name, (next: () => void) => next());
    instead(name, (next: () => void) => next());
    expect(() => PatchFunction(name, own)()).toThrow("own error");
    expect(own).toHaveBeenCalledTimes(1);
    expect(errors).not.toHaveBeenCalled();
  });

  it("lets React wait for something", () => {
    const waiting = Promise.resolve();
    instead(name, () => {
      throw waiting;
    });
    expect(() => double()(1)).toThrow();
    expect(errors).not.toHaveBeenCalled();
  });
});
