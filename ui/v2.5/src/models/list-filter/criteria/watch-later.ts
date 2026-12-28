import { BooleanCriterion, BooleanCriterionOption } from "./criterion";

export const WatchLaterCriterionOption = new BooleanCriterionOption(
  "watch_later",
  "watch_later",
  () => new WatchLaterCriterion()
);

export class WatchLaterCriterion extends BooleanCriterion {
  constructor() {
    super(WatchLaterCriterionOption);
  }
}
