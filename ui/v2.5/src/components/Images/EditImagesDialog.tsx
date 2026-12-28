import React, { useEffect, useMemo, useState } from "react";
import { Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import {
  evictUpdatedImages,
  mutateBulkImageUpdateIDs,
  useBulkImageUpdate,
} from "src/core/StashService";
import { BulkUpdateRating, useIdsOnlyEdit } from "../List/idsOnlyEdit";
import * as GQL from "src/core/generated-graphql";
import { StudioSelect } from "../Shared/Select";
import { ModalComponent } from "../Shared/Modal";
import { MultiSet, MultiSetModeButtons } from "../Shared/MultiSet";
import { URLListInput } from "../Shared/URLField";
import { useToast } from "src/hooks/Toast";
import { useIsAdmin } from "src/hooks/CurrentUser";
import {
  getAggregatePerformerIds,
  getAggregateStateObject,
  getAggregateTagIds,
  getAggregateStudioId,
  getAggregateGalleryIds,
  omitUnchanged,
} from "src/utils/bulkUpdate";
import { faPencilAlt } from "@fortawesome/free-solid-svg-icons";
import { IndeterminateCheckbox } from "../Shared/IndeterminateCheckbox";
import { BulkUpdateFormGroup, BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { BulkUpdateDateInput } from "../Shared/DateInput";
import { getDateError } from "src/utils/yup";

interface IListOperationProps {
  selected: GQL.SlimImageDataFragment[];
  onClose: (applied: boolean) => void;
  // Only the ids of the selected items are loaded, so their current values
  // aren't shown, and the edit is sent in parts.
  idsOnly?: boolean;
}

const imageFields = [
  "favorite",
  "code",
  "rating100",
  "details",
  "organized",
  "photographer",
  "date",
];

// what the current values are worked out from when only ids are loaded
const noItems: never[] = [];

export const EditImagesDialog: React.FC<IListOperationProps> = (
  props: IListOperationProps
) => {
  const intl = useIntl();
  const isAdmin = useIsAdmin();
  const Toast = useToast();

  const [updateInput, setUpdateInput] = useState<GQL.BulkImageUpdateInput>({
    ids: props.selected.map((image) => {
      return image.id;
    }),
  });

  const [performerIds, setPerformerIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });
  const [tagIds, setTagIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });
  const [galleryIds, setGalleryIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });

  const unsetDisabled = props.selected.length < 2;

  const edit = useIdsOnlyEdit({
    idsOnly: props.idsOnly,
    count: props.selected.length,
    singularId: "image",
    pluralId: "images",
    typeName: "image",
    icon: faPencilAlt,
    mutate: mutateBulkImageUpdateIDs,
    evict: evictUpdatedImages,
    onClose: props.onClose,
  });
  const { idsOnly } = edit;
  const loaded = idsOnly ? noItems : props.selected;

  const [dateError, setDateError] = useState<string | undefined>();

  const [updateImages] = useBulkImageUpdate();

  // Network state
  const [isUpdating, setIsUpdating] = useState(false);

  const aggregateState = useMemo(() => {
    const updateState: Partial<GQL.BulkImageUpdateInput> = {};
    const state = loaded;
    updateState.studio_id = getAggregateStudioId(loaded);
    const updateTagIds = getAggregateTagIds(loaded);
    const updatePerformerIds = getAggregatePerformerIds(loaded);
    const updateGalleryIds = getAggregateGalleryIds(loaded);
    let first = true;

    state.forEach((image: GQL.SlimImageDataFragment) => {
      getAggregateStateObject(updateState, image, imageFields, first);
      first = false;
    });

    return {
      state: updateState,
      tagIds: updateTagIds,
      performerIds: updatePerformerIds,
      galleryIds: updateGalleryIds,
    };
  }, [loaded]);

  // update initial state from aggregate
  useEffect(() => {
    setUpdateInput((current) => ({ ...current, ...aggregateState.state }));
  }, [aggregateState]);

  useEffect(() => {
    setDateError(getDateError(updateInput.date ?? "", intl));
  }, [updateInput.date, intl]);

  function setUpdateField(input: Partial<GQL.BulkImageUpdateInput>) {
    setUpdateInput((current) => ({ ...current, ...input }));
  }

  function getImageInput(): GQL.BulkImageUpdateInput {
    const imageInput: GQL.BulkImageUpdateInput = {
      ...omitUnchanged(updateInput, aggregateState.state, [
        ...imageFields,
        "studio_id",
      ]),
      tag_ids: tagIds,
      performer_ids: performerIds,
      gallery_ids: galleryIds,
    };

    // we don't have unset functionality for the rating star control
    // so need to determine if we are setting a rating or not
    imageInput.rating100 = edit.ratingInput(
      updateInput.rating100,
      aggregateState.state.rating100
    );

    // organized may only be changed by administrators
    if (!isAdmin) {
      imageInput.organized = undefined;
    }

    return imageInput;
  }

  async function onSave() {
    if (idsOnly) {
      edit.start(getImageInput());
      return;
    }

    setIsUpdating(true);
    try {
      await updateImages({ variables: { input: getImageInput() } });
      Toast.success(
        intl.formatMessage(
          { id: "toast.updated_entity" },
          { entity: intl.formatMessage({ id: "images" }).toLocaleLowerCase() }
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
        show
        icon={faPencilAlt}
        header={edit.header}
        accept={{
          onClick: onSave,
          text: edit.applyText,
        }}
        disabled={isUpdating || !!dateError}
        cancel={{
          onClick: () => props.onClose(false),
          text: intl.formatMessage({ id: "actions.cancel" }),
          variant: "secondary",
        }}
        isRunning={isUpdating}
      >
        {edit.note()}
        <Form>
          <Form.Group controlId="favorite">
            <IndeterminateCheckbox
              setChecked={(checked) => setUpdateField({ favorite: checked })}
              checked={updateInput.favorite ?? undefined}
              label={intl.formatMessage({ id: "favourite" })}
            />
          </Form.Group>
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

          <BulkUpdateFormGroup name="scene_code">
            <BulkUpdateTextInput
              value={updateInput.code}
              valueChanged={(newValue) => setUpdateField({ code: newValue })}
              unsetDisabled={unsetDisabled}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="urls" inline={false}>
            <MultiSetModeButtons
              mode={updateInput.urls?.mode ?? GQL.BulkUpdateIdMode.Add}
              onSetMode={(mode) =>
                setUpdateField({
                  urls: { mode, values: updateInput.urls?.values ?? [] },
                })
              }
              disabled={isUpdating}
            />
            <URLListInput
              value={updateInput.urls?.values ?? []}
              setValue={(values) =>
                setUpdateField({
                  urls: {
                    mode: updateInput.urls?.mode ?? GQL.BulkUpdateIdMode.Add,
                    values,
                  },
                })
              }
              readOnly={isUpdating}
            />
            {edit.setWarning(updateInput.urls?.mode, "urls")}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="date">
            <BulkUpdateDateInput
              value={updateInput.date}
              valueChanged={(newValue) => setUpdateField({ date: newValue })}
              unsetDisabled={unsetDisabled}
              error={dateError}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="photographer">
            <BulkUpdateTextInput
              value={updateInput.photographer}
              valueChanged={(newValue) =>
                setUpdateField({ photographer: newValue })
              }
              unsetDisabled={unsetDisabled}
            />
          </BulkUpdateFormGroup>
          <BulkUpdateFormGroup name="studio">
            <StudioSelect
              onSelect={(items) =>
                setUpdateField({
                  studio_id: items.length > 0 ? items[0]?.id : undefined,
                })
              }
              ids={updateInput.studio_id ? [updateInput.studio_id] : []}
              isDisabled={isUpdating}
              menuPortalTarget={document.body}
            />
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

          <BulkUpdateFormGroup name="galleries" inline={false}>
            <MultiSet
              type="galleries"
              disabled={isUpdating}
              onUpdate={(itemIDs) => {
                setGalleryIds((c) => ({ ...c, ids: itemIDs }));
              }}
              onSetMode={(newMode) => {
                setGalleryIds((c) => ({ ...c, mode: newMode }));
              }}
              ids={galleryIds.ids ?? []}
              existingIds={aggregateState.galleryIds}
              mode={galleryIds.mode}
              menuPortalTarget={document.body}
            />
            {edit.setWarning(galleryIds.mode, "galleries")}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="tags" inline={false}>
            <MultiSet
              type={"tags"}
              tagsFor={GQL.TagObjectType.Image}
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
