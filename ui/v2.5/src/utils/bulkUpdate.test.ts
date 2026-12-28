import { describe, expect, it } from "vitest";
import {
  getAggregateInputValue,
  getAggregateNumberInput,
  getAggregateStateObject,
  omitUnchanged,
} from "./bulkUpdate";

describe("omitUnchanged", () => {
  const fields = ["organized", "description"];
  type Input = {
    ids: string[];
    organized?: boolean;
    description?: string | null;
  };

  function initialOf(...items: Partial<Input>[]) {
    const state = {} as Input;
    items.forEach((item, i) => {
      getAggregateStateObject(state, item, fields, i === 0);
    });
    return state;
  }

  it("leaves out fields that weren't touched", () => {
    const initial = initialOf({ organized: false }, { organized: false });
    expect(
      omitUnchanged(
        { ...initial, ids: ["1"], description: "new" },
        initial,
        fields
      )
    ).toEqual({ ids: ["1"], description: "new" });
  });

  it("sends a choice for items that differed", () => {
    const mixed = initialOf({ organized: true }, { organized: false });
    expect(mixed.organized).toBeUndefined();
    for (const organized of [true, false]) {
      expect(omitUnchanged({ ...mixed, organized }, mixed, fields)).toEqual({
        organized,
      });
    }
    expect(omitUnchanged(mixed, mixed, fields)).toEqual({});
  });

  it("sends an emptied field", () => {
    const initial = initialOf({ description: "old" });
    expect(
      omitUnchanged({ ...initial, description: null }, initial, fields)
    ).toEqual({ description: null });
  });
});

describe("getAggregateInputValue", () => {
  it("omits untouched shared values and nulls", () => {
    expect(getAggregateInputValue(80, 80)).toBeUndefined();
    expect(getAggregateInputValue(null, null)).toBeUndefined();
    expect(getAggregateInputValue(undefined, undefined)).toBeUndefined();
    expect(getAggregateInputValue(undefined, null)).toBeUndefined();
  });

  it("sends null when clearing a shared value and sends new values", () => {
    expect(getAggregateInputValue(undefined, 80)).toBeNull();
    expect(getAggregateInputValue(60, 80)).toBe(60);
    expect(getAggregateInputValue(60, null)).toBe(60);
    expect(getAggregateInputValue(60, undefined)).toBe(60);
  });
});

describe("getAggregateNumberInput", () => {
  it("omits untouched shared numbers and nulls", () => {
    expect(getAggregateNumberInput("170", "170")).toBeUndefined();
    expect(getAggregateNumberInput(null, null)).toBeUndefined();
    expect(getAggregateNumberInput("", null)).toBeUndefined();
    expect(getAggregateNumberInput(undefined, "170")).toBeUndefined();
  });

  it("parses changed numbers and sends null when cleared", () => {
    expect(getAggregateNumberInput("175", "170")).toBe(175);
    expect(getAggregateNumberInput("175", null)).toBe(175);
    expect(getAggregateNumberInput("", "170")).toBeNull();
    expect(getAggregateNumberInput("", undefined)).toBeNull();
  });
});
