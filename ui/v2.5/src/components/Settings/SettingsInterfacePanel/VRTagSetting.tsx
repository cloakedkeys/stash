import React from "react";
import { TagIDSelect } from "src/components/Tags/TagSelect";
import { useVRTagIDs } from "src/hooks/useVRTags";
import { Setting } from "../Inputs";
import { useSettings } from "../context";

export const VRTagSetting: React.FC = () => {
  const { ui, saveUI } = useSettings();
  const ids = useVRTagIDs(ui);

  return (
    <Setting
      id="vr-tag"
      headingID="config.ui.scene_player.options.vr_tag.heading"
      subHeadingID="config.ui.scene_player.options.vr_tag.description"
    >
      <TagIDSelect
        className="vr-tag-select"
        isMulti
        creatable={false}
        ids={ids}
        onSelect={(tags) =>
          saveUI({
            vrTagIds: tags.map((t) => t.id),
            vrTag: tags[0]?.name ?? "",
          })
        }
      />
    </Setting>
  );
};
