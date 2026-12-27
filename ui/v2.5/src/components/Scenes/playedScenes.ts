import { CriterionModifier } from "src/core/generated-graphql";
import {
  createMandatoryNumberCriterionOption,
  NumberCriterion,
} from "src/models/list-filter/criteria/criterion";
import { ListFilterModel } from "src/models/list-filter/filter";

const PlayCountCriterionOption =
  createMandatoryNumberCriterionOption("play_count");

/**
 * Limits a filter to scenes that were played. It's a condition of its own, so
 * the user can still add one for the play count.
 */
export function playedScenesFilterHook(filter: ListFilterModel) {
  const played = new NumberCriterion(PlayCountCriterionOption);
  played.modifier = CriterionModifier.GreaterThan;
  played.value = { value: 0, value2: undefined };
  filter.criteria.push(played);
  return filter;
}
