import React from "react";
import { TagSelect } from "src/components/Tags/TagSelect";
import { useExistingTags } from "src/hooks/useExistingTags";
import { useVRTagIDs } from "src/hooks/useVRTags";
import { Setting } from "../Inputs";
import { useSettings } from "../context";

export const VRTagSetting: React.FC = () => {
  const { ui, saveUI } = useSettings();
  const tags = useExistingTags(useVRTagIDs(ui));

  return (
    <Setting
      id="vr-tag"
      headingID="config.ui.scene_player.options.vr_tag.heading"
      subHeadingID="config.ui.scene_player.options.vr_tag.description"
    >
      <TagSelect
        className="vr-tag-select"
        isMulti
        creatable={false}
        // choosing one before the others are known would drop them
        isDisabled={!tags}
        values={tags}
        onSelect={(selected) =>
          saveUI({
            vrTagIds: selected.map((t) => t.id),
            vrTag: selected[0]?.name ?? "",
          })
        }
      />
    </Setting>
  );
};
