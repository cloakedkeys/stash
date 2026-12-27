import React from "react";
import { IUIConfig } from "src/core/config";
import * as GQL from "src/core/generated-graphql";
import { BooleanSetting } from "../Inputs";

/** The saved choice, from the same places as the task in Settings */
export function aliasesByDefault(
  configuration?: Pick<GQL.ConfigDataFragment, "defaults" | "ui">
) {
  const saved: GQL.AutoTagMetadataInput | undefined | null =
    (configuration?.ui as IUIConfig | undefined)?.taskDefaults?.autoTag ??
    configuration?.defaults.autoTag;
  return saved?.use_performer_aliases ?? false;
}

interface IAutoTagOptions {
  options: GQL.AutoTagMetadataInput;
  setOptions: (s: GQL.AutoTagMetadataInput) => void;
}

export const AutoTagOptions: React.FC<IAutoTagOptions> = ({
  options,
  setOptions: setOptionsState,
}) => {
  const { performers, studios, tags } = options;
  const wildcard = ["*"];

  function set(v?: boolean) {
    if (v) {
      return wildcard;
    }
    return [];
  }

  function setOptions(input: Partial<GQL.AutoTagMetadataInput>) {
    setOptionsState({ ...options, ...input });
  }

  return (
    <>
      <BooleanSetting
        id="autotag-performers"
        checked={!!performers?.length}
        headingID="performers"
        onChange={(v) => setOptions({ performers: set(v) })}
      />
      <BooleanSetting
        id="autotag-longest-match-only"
        checked={
          !!options.longest_match_only || !!options.use_performer_aliases
        }
        disabled={!!options.use_performer_aliases}
        headingID="config.tasks.auto_tag.longest_match_only.heading"
        subHeadingID="config.tasks.auto_tag.longest_match_only.description"
        onChange={(v) => setOptions({ longest_match_only: v })}
      />
      <BooleanSetting
        id="autotag-use-performer-aliases"
        checked={!!options.use_performer_aliases}
        headingID="config.tasks.auto_tag.use_performer_aliases.heading"
        subHeadingID="config.tasks.auto_tag.use_performer_aliases.description"
        onChange={(v) => setOptions({ use_performer_aliases: v })}
      />
      <BooleanSetting
        id="autotag-studios"
        checked={!!studios?.length}
        headingID="studios"
        onChange={(v) => setOptions({ studios: set(v) })}
      />
      <BooleanSetting
        id="autotag-tags"
        checked={!!tags?.length}
        headingID="tags"
        onChange={(v) => setOptions({ tags: set(v) })}
      />
      <BooleanSetting
        id="autotag-dates"
        checked={!!options.set_date}
        headingID="config.tasks.auto_tag.set_date.heading"
        subHeadingID="config.tasks.auto_tag.set_date.description"
        onChange={(v) => setOptions({ set_date: v })}
      />
    </>
  );
};
