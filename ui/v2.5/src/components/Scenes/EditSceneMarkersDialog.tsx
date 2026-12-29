import React, { useEffect, useMemo, useState } from "react";
import { Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import {
  evictUpdatedSceneMarkers,
  mutateBulkSceneMarkerUpdateIDs,
  useBulkSceneMarkerUpdate,
} from "src/core/StashService";
import { BulkUpdateRating, useIdsOnlyEdit } from "../List/idsOnlyEdit";
import * as GQL from "src/core/generated-graphql";
import { ModalComponent } from "../Shared/Modal";
import { useToast } from "src/hooks/Toast";
import { MultiSet } from "../Shared/MultiSet";
import {
  getAggregatePerformerIds,
  getAggregateState,
  getAggregateStateObject,
  omitUnchanged,
} from "src/utils/bulkUpdate";
import { BulkUpdateFormGroup, BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { faPencilAlt } from "@fortawesome/free-solid-svg-icons";
import { TagSelect } from "../Shared/Select";

interface IListOperationProps {
  selected: GQL.SceneMarkerDataFragment[];
  onClose: (applied: boolean) => void;
  // Only the ids of the selected items are loaded, so their current values
  // aren't shown, and the edit is sent in parts.
  idsOnly?: boolean;
}

const scenemarkerFields = ["title", "rating100"];

// what the current values are worked out from when only ids are loaded
const noItems: never[] = [];

export const EditSceneMarkersDialog: React.FC<IListOperationProps> = (
  props: IListOperationProps
) => {
  const intl = useIntl();
  const Toast = useToast();

  const [updateInput, setUpdateInput] =
    useState<GQL.BulkSceneMarkerUpdateInput>({
      ids: props.selected.map((scenemarker) => {
        return scenemarker.id;
      }),
    });

  const [tagIds, setTagIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });
  const [performerIds, setPerformerIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });

  const unsetDisabled = props.selected.length < 2;

  const edit = useIdsOnlyEdit({
    idsOnly: props.idsOnly,
    count: props.selected.length,
    singularId: "marker",
    pluralId: "markers",
    typeName: "scene marker",
    icon: faPencilAlt,
    mutate: mutateBulkSceneMarkerUpdateIDs,
    evict: evictUpdatedSceneMarkers,
    onClose: props.onClose,
  });
  const { idsOnly } = edit;
  const loaded = idsOnly ? noItems : props.selected;

  const [updateSceneMarkers] = useBulkSceneMarkerUpdate();

  // Network state
  const [isUpdating, setIsUpdating] = useState(false);

  const aggregateState = useMemo(() => {
    const updateState: Partial<GQL.BulkSceneMarkerUpdateInput> = {};
    const state = loaded;
    let updateTagIds: string[] = [];
    let first = true;

    state.forEach((scenemarker: GQL.SceneMarkerDataFragment) => {
      getAggregateStateObject(
        updateState,
        scenemarker,
        scenemarkerFields,
        first
      );

      // sceneMarker data fragment doesn't have primary_tag_id, so handle separately
      updateState.primary_tag_id = getAggregateState(
        updateState.primary_tag_id,
        scenemarker.primary_tag.id,
        first
      );

      const thisTagIDs = (scenemarker.tags ?? []).map((p) => p.id).sort();

      updateTagIds = getAggregateState(updateTagIds, thisTagIDs, first) ?? [];

      first = false;
    });

    return {
      state: updateState,
      tagIds: updateTagIds,
      performerIds: getAggregatePerformerIds(state),
    };
  }, [loaded]);

  // update initial state from aggregate
  useEffect(() => {
    setUpdateInput((current) => ({ ...current, ...aggregateState.state }));
  }, [aggregateState]);

  function setUpdateField(input: Partial<GQL.BulkSceneMarkerUpdateInput>) {
    setUpdateInput((current) => ({ ...current, ...input }));
  }

  function getSceneMarkerInput(): GQL.BulkSceneMarkerUpdateInput {
    const sceneMarkerInput: GQL.BulkSceneMarkerUpdateInput = {
      ...omitUnchanged(updateInput, aggregateState.state, [
        ...scenemarkerFields,
        "primary_tag_id",
      ]),
      tag_ids: tagIds,
      performer_ids: performerIds,
    };

    // the star control can't unset, so a rating is only sent when it was set
    // or all the markers had the same one; it is the current user's own
    sceneMarkerInput.rating100 = edit.ratingInput(
      updateInput.rating100,
      aggregateState.state.rating100
    );

    return sceneMarkerInput;
  }

  async function onSave() {
    if (idsOnly) {
      edit.start(getSceneMarkerInput());
      return;
    }

    setIsUpdating(true);
    try {
      await updateSceneMarkers({
        variables: {
          input: getSceneMarkerInput(),
        },
      });
      Toast.success(
        intl.formatMessage(
          { id: "toast.updated_entity" },
          {
            entity: intl.formatMessage({ id: "markers" }).toLocaleLowerCase(),
          }
        )
      );
      props.onClose(true);
    } catch (e) {
      Toast.error(e);
    }
    setIsUpdating(false);
  }

  function render() {
    if (edit.runDialog) return edit.runDialog;

    return (
      <ModalComponent
        dialogClassName="edit-scenemarkers-dialog"
        show
        icon={faPencilAlt}
        header={edit.header}
        accept={{
          onClick: onSave,
          text: edit.applyText,
        }}
        cancel={{
          onClick: () => props.onClose(false),
          text: intl.formatMessage({ id: "actions.cancel" }),
          variant: "secondary",
        }}
        isRunning={isUpdating}
      >
        {edit.note()}
        <Form>
          <BulkUpdateFormGroup name="title">
            <BulkUpdateTextInput
              value={updateInput.title}
              valueChanged={(newValue) => setUpdateField({ title: newValue })}
              unsetDisabled={unsetDisabled}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="rating">
            <BulkUpdateRating
              value={updateInput.rating100}
              idsOnly={idsOnly}
              changed={edit.ratingChanged}
              disabled={isUpdating}
              onSetRating={(value) => {
                setUpdateField({ rating100: value });
                edit.setRatingChanged(true);
              }}
              onUnset={() => {
                setUpdateField({ rating100: undefined });
                edit.setRatingChanged(false);
              }}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="primary-tag" messageId="primary_tag">
            <TagSelect
              forType={GQL.TagObjectType.SceneMarker}
              onSelect={(t) => setUpdateField({ primary_tag_id: t[0]?.id })}
              ids={
                updateInput.primary_tag_id ? [updateInput.primary_tag_id] : []
              }
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="tags" inline={false}>
            <MultiSet
              type={"tags"}
              tagsFor={GQL.TagObjectType.SceneMarker}
              disabled={isUpdating}
              onUpdate={(itemIDs) => {
                setTagIds((c) => ({ ...c, ids: itemIDs }));
              }}
              onSetMode={(newMode) => {
                setTagIds((c) => ({ ...c, mode: newMode }));
              }}
              ids={tagIds.ids ?? []}
              existingIds={aggregateState.tagIds ?? []}
              mode={tagIds.mode}
              menuPortalTarget={document.body}
            />
            {edit.setWarning(tagIds.mode, "tags")}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="performers" inline={false}>
            <MultiSet
              type={"performers"}
              disabled={isUpdating}
              onUpdate={(itemIDs) => {
                setPerformerIds((c) => ({ ...c, ids: itemIDs }));
              }}
              onSetMode={(newMode) => {
                setPerformerIds((c) => ({ ...c, mode: newMode }));
              }}
              ids={performerIds.ids ?? []}
              existingIds={aggregateState.performerIds}
              mode={performerIds.mode}
              menuPortalTarget={document.body}
            />
            {edit.setWarning(performerIds.mode, "performers")}
          </BulkUpdateFormGroup>
        </Form>
      </ModalComponent>
    );
  }

  return render();
};
