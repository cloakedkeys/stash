import { expect, it } from "vitest";
import { GenderEnum } from "src/core/generated-graphql";
import { withDefaultGender } from "./gender";

it("fills in the gender only if there isn't one", () => {
  const { Male, Female } = GenderEnum;
  const input = { name: "Someone", country: "CH" };

  expect(withDefaultGender(input, Male)).toEqual({ ...input, gender: Male });
  expect(withDefaultGender({ ...input, gender: null }, Male).gender).toBe(Male);
  expect(withDefaultGender({ ...input, gender: Female }, Male).gender).toBe(
    Female
  );
});

it("changes nothing without a default", () => {
  const input = { name: "Someone" };
  expect(withDefaultGender(input, undefined)).toBe(input);
});
