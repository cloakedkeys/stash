import { CriterionModifier } from "src/core/generated-graphql";
import {
  allLanguages,
  currentLanguageName,
  languageSearchText,
  languageToSave,
  valueToCode,
} from "src/utils/caption";
import { ModifierCriterionOption, StringCriterion } from "./criterion";

const languageStrings = Array.from(allLanguages().values());

export const CaptionsCriterionOption = new ModifierCriterionOption({
  messageID: "captions",
  type: "captions",
  modifierOptions: [
    CriterionModifier.Includes,
    CriterionModifier.Excludes,
    CriterionModifier.IsNull,
    CriterionModifier.NotNull,
  ],
  defaultModifier: CriterionModifier.Includes,
  options: languageStrings,
  optionSearchText: languageSearchText,
  makeCriterion: () => new CaptionCriterion(),
});

export class CaptionCriterion extends StringCriterion {
  constructor() {
    super(CaptionsCriterionOption);
  }

  // Filters saved with an old language name show and edit as the current name.
  protected decodeValue(v: unknown) {
    super.decodeValue(typeof v === "string" ? currentLanguageName(v) : v);
  }

  protected encodeValue() {
    return languageToSave(this.value);
  }

  public applyToSavedCriterion(input: Record<string, unknown>) {
    input[this.criterionOption.type] = {
      value: languageToSave(this.value),
      modifier: this.modifier,
    };
  }

  public setFromSavedCriterion(criterion: unknown) {
    super.setFromSavedCriterion(criterion);
    this.value = currentLanguageName(this.value);
  }

  public toCriterionInput() {
    const value = valueToCode(this.value) ?? "";

    return {
      value,
      modifier: this.modifier,
    };
  }
}
