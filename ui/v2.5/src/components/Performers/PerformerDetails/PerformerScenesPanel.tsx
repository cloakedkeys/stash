import React, { useId, useState } from "react";
import { Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import { FilteredSceneList } from "src/components/Scenes/SceneList";
import { usePerformerFilterHook } from "src/core/performers";
import { View } from "src/components/List/views";
import { PatchComponent } from "src/patch";

interface IPerformerDetailsProps {
  active: boolean;
  performer: GQL.PerformerDataFragment;
}

export const PerformerScenesPanel: React.FC<IPerformerDetailsProps> =
  PatchComponent("PerformerScenesPanel", ({ active, performer }) => {
    const intl = useIntl();
    const id = useId();
    const [tagsApply, setTagsApply] = useState(false);
    const filterHook = usePerformerFilterHook(performer, tagsApply);
    return (
      <>
        <Form.Check
          type="switch"
          id={`${id}-tags-apply`}
          className="performer-scenes-tags-apply"
          label={intl.formatMessage({ id: "performer_credit.tags_apply" })}
          title={intl.formatMessage({
            id: "performer_credit.tags_apply_description",
          })}
          checked={tagsApply}
          onChange={(e) => setTagsApply(e.currentTarget.checked)}
        />
        <FilteredSceneList
          filterHook={filterHook}
          alterQuery={active}
          view={View.PerformerScenes}
        />
      </>
    );
  });
