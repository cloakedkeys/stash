import React, { useEffect, useMemo, useState } from "react";
import { Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import {
  evictUpdatedStudios,
  mutateBulkStudioUpdateIDs,
  useBulkStudioUpdate,
} from "src/core/StashService";
import { BulkUpdateRating, useIdsOnlyEdit } from "../List/idsOnlyEdit";
import * as GQL from "src/core/generated-graphql";
import { ModalComponent } from "../Shared/Modal";
import { useToast } from "src/hooks/Toast";
import { useIsAdmin } from "src/hooks/CurrentUser";
import { MultiSet } from "../Shared/MultiSet";
import {
  getAggregateState,
  getAggregateStateObject,
  omitUnchanged,
} from "src/utils/bulkUpdate";
import { IndeterminateCheckbox } from "../Shared/IndeterminateCheckbox";
import { BulkUpdateFormGroup, BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { faPencilAlt } from "@fortawesome/free-solid-svg-icons";
import { StudioSelect } from "../Shared/Select";

interface IListOperationProps {
  selected: GQL.SlimStudioDataFragment[];
  onClose: (applied: boolean) => void;
  // Only the ids of the selected items are loaded, so their current values
  // aren't shown, and the edit is sent in parts.
  idsOnly?: boolean;
}

const studioFields = [
  "favorite",
  "rating100",
  "details",
  "ignore_auto_tag",
  "organized",
];

// what the current values are worked out from when only ids are loaded
const noItems: never[] = [];

export const EditStudiosDialog: React.FC<IListOperationProps> = (
  props: IListOperationProps
) => {
  const intl = useIntl();
  const isAdmin = useIsAdmin();
  const Toast = useToast();

  const [updateInput, setUpdateInput] = useState<GQL.BulkStudioUpdateInput>({
    ids: props.selected.map((studio) => {
      return studio.id;
    }),
  });

  const [tagIds, setTagIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });

  const unsetDisabled = props.selected.length < 2;

  const edit = useIdsOnlyEdit({
    idsOnly: props.idsOnly,
    count: props.selected.length,
    singularId: "studio",
    pluralId: "studios",
    typeName: "studio",
    icon: faPencilAlt,
    mutate: mutateBulkStudioUpdateIDs,
    evict: evictUpdatedStudios,
    onClose: props.onClose,
  });
  const { idsOnly } = edit;
  const loaded = idsOnly ? noItems : props.selected;

  const [updateStudios] = useBulkStudioUpdate();

  // Network state
  const [isUpdating, setIsUpdating] = useState(false);

  const aggregateState = useMemo(() => {
    const updateState: Partial<GQL.BulkStudioUpdateInput> = {};
    const state = loaded;
    let updateTagIds: string[] = [];
    let first = true;

    state.forEach((studio: GQL.SlimStudioDataFragment) => {
      getAggregateStateObject(updateState, studio, studioFields, first);

      // studio data fragment doesn't have parent_id, so handle separately
      updateState.parent_id = getAggregateState(
        updateState.parent_id,
        studio.parent_studio?.id,
        first
      );

      const studioTagIDs = (studio.tags ?? []).map((p) => p.id).sort();

      updateTagIds = getAggregateState(updateTagIds, studioTagIDs, first) ?? [];

      first = false;
    });

    return { state: updateState, tagIds: updateTagIds };
  }, [loaded]);

  // update initial state from aggregate
  useEffect(() => {
    setUpdateInput((current) => ({ ...current, ...aggregateState.state }));
  }, [aggregateState]);

  function setUpdateField(input: Partial<GQL.BulkStudioUpdateInput>) {
    setUpdateInput((current) => ({ ...current, ...input }));
  }

  function getStudioInput(): GQL.BulkStudioUpdateInput {
    const studioInput: GQL.BulkStudioUpdateInput = {
      ...omitUnchanged(updateInput, aggregateState.state, [
        ...studioFields,
        "parent_id",
      ]),
      tag_ids: tagIds,
    };

    // we don't have unset functionality for the rating star control
    // so need to determine if we are setting a rating or not
    studioInput.rating100 = edit.ratingInput(
      updateInput.rating100,
      aggregateState.state.rating100
    );

    // organized and ignore_auto_tag may only be changed by administrators
    if (!isAdmin) {
      studioInput.organized = undefined;
      studioInput.ignore_auto_tag = undefined;
    }

    return studioInput;
  }

  async function onSave() {
    if (idsOnly) {
      edit.start(getStudioInput());
      return;
    }

    setIsUpdating(true);
    try {
      await updateStudios({
        variables: {
          input: getStudioInput(),
        },
      });
      Toast.success(
        intl.formatMessage(
          { id: "toast.updated_entity" },
          {
            entity: intl.formatMessage({ id: "studios" }).toLocaleLowerCase(),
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
        dialogClassName="edit-studios-dialog"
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
          <BulkUpdateFormGroup name="parent-studio" messageId="parent_studio">
            <StudioSelect
              onSelect={(items) =>
                setUpdateField({
                  parent_id: items.length > 0 ? items[0]?.id : undefined,
                })
              }
              ids={updateInput.parent_id ? [updateInput.parent_id] : []}
              isDisabled={isUpdating}
              menuPortalTarget={document.body}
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

          <Form.Group controlId="favorite">
            <IndeterminateCheckbox
              setChecked={(checked) => setUpdateField({ favorite: checked })}
              checked={updateInput.favorite ?? undefined}
              label={intl.formatMessage({ id: "favourite" })}
            />
          </Form.Group>

          <BulkUpdateFormGroup name="tags" inline={false}>
            <MultiSet
              type={"tags"}
              tagsFor={GQL.TagObjectType.Studio}
              disabled={isUpdating}
              onUpdate={(itemIDs) => {
                setTagIds((c) => ({ ...c, ids: itemIDs }));
              }}
              onSetMode={(newMode) => {
                setTagIds((c) => ({ ...c, mode: newMode }));
              }}
              ids={tagIds.ids ?? []}
              existingIds={aggregateState.tagIds}
              mode={tagIds.mode}
              menuPortalTarget={document.body}
            />
            {edit.setWarning(tagIds.mode, "tags")}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="details" inline={false}>
            <BulkUpdateTextInput
              value={updateInput.details}
              valueChanged={(newValue) => setUpdateField({ details: newValue })}
              unsetDisabled={unsetDisabled}
              as="textarea"
            />
          </BulkUpdateFormGroup>

          {isAdmin && (
            <Form.Group controlId="ignore-auto-tags">
              <IndeterminateCheckbox
                label={intl.formatMessage({ id: "ignore_auto_tag" })}
                setChecked={(checked) =>
                  setUpdateField({ ignore_auto_tag: checked })
                }
                checked={updateInput.ignore_auto_tag ?? undefined}
              />
            </Form.Group>
          )}

          {isAdmin && (
            <Form.Group controlId="organized">
              <IndeterminateCheckbox
                label={intl.formatMessage({ id: "organized" })}
                setChecked={(checked) => setUpdateField({ organized: checked })}
                checked={updateInput.organized ?? undefined}
              />
            </Form.Group>
          )}
        </Form>
      </ModalComponent>
    );
  }

  return render();
};
