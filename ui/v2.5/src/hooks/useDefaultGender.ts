import * as GQL from "src/core/generated-graphql";
import { usePerformerCreate } from "src/core/StashService";
import { stringToGender, withDefaultGender } from "src/utils/gender";
import { useConfigurationContextOptional } from "./Config";

/** The gender from the settings for new performers, or undefined for none. */
export function useDefaultGender() {
  const config = useConfigurationContextOptional();
  return stringToGender(config?.configuration?.ui.defaultGender);
}

/**
 * For creating a performer without a form that shows the gender, such as from
 * a name in a list or from scraped data.
 */
export function useCreatePerformer() {
  const [create] = usePerformerCreate();
  const defaultGender = useDefaultGender();

  return (input: GQL.PerformerCreateInput) =>
    create({ variables: { input: withDefaultGender(input, defaultGender) } });
}
