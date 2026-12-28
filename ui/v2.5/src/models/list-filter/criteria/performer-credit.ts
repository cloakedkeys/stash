import { IntlShape } from "react-intl";
import { PerformerCreditCriterionInput } from "src/core/generated-graphql";
import { Criterion, CriterionOption } from "./criterion";

// Not offered in the filter editor: the performer page's scene list makes it
// from its tag filter, when the tags are to apply to the performer.
export const PerformerCreditCriterionOption = new CriterionOption({
  messageID: "performer_credit.tags_apply",
  type: "performer_credit",
  hidden: true,
  makeCriterion: () => new PerformerCreditCriterion(),
});

export class PerformerCreditCriterion extends Criterion {
  public value: PerformerCreditCriterionInput = { performer_ids: [] };

  constructor() {
    super(PerformerCreditCriterionOption);
  }

  protected cloneValues() {
    this.value = {
      ...this.value,
      performer_ids: [...this.value.performer_ids],
      tag_ids: this.value.tag_ids ? [...this.value.tag_ids] : undefined,
    };
  }

  public getLabel(intl: IntlShape): string {
    return intl.formatMessage({ id: this.criterionOption.messageID });
  }

  public toQueryParams(): Record<string, unknown> {
    return { type: this.criterionOption.type, value: this.value };
  }

  public fromDecodedParams(i: Record<string, unknown>): void {
    this.value = i.value as PerformerCreditCriterionInput;
  }

  public applyToCriterionInput(input: Record<string, unknown>): void {
    input.performer_credit = this.value;
  }

  public applyToSavedCriterion(input: Record<string, unknown>): void {
    input.performer_credit = this.value;
  }

  public setFromSavedCriterion(criterion: unknown): void {
    this.value = criterion as PerformerCreditCriterionInput;
  }
}
