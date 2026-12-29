import { describe, expect, it } from "vitest";
import {
  creditedAs,
  creditsFromScene,
  creditsInput,
  emptyCredit,
  keepCredits,
  setCredit,
} from "./performerCredits";

const jane = { id: "1", name: "Jane Doe" };

describe("performer credits in the scene edit form", () => {
  it("keeps only the credits that say something", () => {
    expect(
      creditsFromScene([
        {
          performer: { id: "1" },
          credited_as: "Jane",
          role: null,
          main: false,
          tags: [{ id: "9" }],
        },
        { performer: { id: "2" }, credited_as: "", role: null, main: null },
      ])
    ).toEqual({
      "1": { credited_as: "Jane", role: "", main: false, tag_ids: ["9"] },
    });
    expect(creditsFromScene(undefined)).toEqual({});
  });

  it("removes a credit that was emptied", () => {
    const credits = setCredit({}, "1", { ...emptyCredit(), role: "Lead" });
    expect(credits).toEqual({
      "1": { credited_as: "", role: "Lead", main: null, tag_ids: [] },
    });
    expect(setCredit(credits, "1", { ...emptyCredit(), role: "  " })).toEqual(
      {}
    );
  });

  it("drops the credits of performers who left", () => {
    const credits = setCredit({}, "1", { ...emptyCredit(), role: "Lead" });
    expect(keepCredits(credits, ["2"])).toEqual({});
    expect(keepCredits(credits, ["2", "1"])).toEqual(credits);
  });

  it("sends every performer in order, trimmed, empty as null", () => {
    const credits = setCredit({}, "2", {
      credited_as: " Jane ",
      role: "",
      main: true,
      tag_ids: ["9"],
    });
    expect(creditsInput(["2", "1"], credits)).toEqual([
      {
        performer_id: "2",
        credited_as: "Jane",
        role: null,
        main: true,
        tag_ids: ["9"],
      },
      {
        performer_id: "1",
        credited_as: null,
        role: null,
        main: null,
        tag_ids: [],
      },
    ]);
  });

  it("names the credit only when it isn't the performer's own name", () => {
    const credits = [
      { performer: { id: "1" }, credited_as: "Jane" },
      { performer: { id: "2" }, credited_as: "John Roe" },
    ];
    expect(creditedAs(credits, jane)).toBe("Jane");
    expect(creditedAs(credits, { id: "2", name: "John Roe" })).toBeUndefined();
    expect(creditedAs(credits, { id: "3", name: "Sam" })).toBeUndefined();
    expect(creditedAs(undefined, jane)).toBeUndefined();
  });
});
