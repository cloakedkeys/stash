import { CriterionModifier } from "src/core/generated-graphql";
import { ModifierCriterion } from "./criteria/criterion";
import { ListFilterModel } from "./filter";

export function filterByName(filter: ListFilterModel, name: string) {
  const criterion = filter.makeCriterion("name") as ModifierCriterion<string>;
  criterion.modifier = CriterionModifier.Equals;
  criterion.value = name.trim();
  filter.criteria = [criterion];
}

export function filterByStashID(filter: ListFilterModel, stashID: string) {
  const stashCriterion = filter.makeCriterion(
    "stash_id_endpoint"
  ) as ModifierCriterion<{ endpoint: string; stashID: string }>;
  stashCriterion.modifier = CriterionModifier.Equals;
  stashCriterion.value = { endpoint: "", stashID: stashID.trim() };
  filter.criteria = [stashCriterion];
}
