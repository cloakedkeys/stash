import React, { useEffect, useMemo, useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import {
  evictUpdatedScenes,
  mutateBulkSceneUpdateIDs,
  useBulkSceneUpdate,
} from "src/core/StashService";
import * as GQL from "src/core/generated-graphql";
import { StudioSelect } from "../Shared/Select";
import { ModalComponent } from "../Shared/Modal";
import { MultiSet } from "../Shared/MultiSet";
import { useToast } from "src/hooks/Toast";
import { useIsAdmin } from "src/hooks/CurrentUser";
import { RatingSystem } from "../Shared/Rating/RatingSystem";
import {
  getAggregateInputValue,
  getAggregateGroupIds,
  getAggregatePerformerIds,
  getAggregateStateObject,
  getAggregateTagIds,
  getAggregateStudioId,
} from "src/utils/bulkUpdate";
import { faBan, faPencilAlt } from "@fortawesome/free-solid-svg-icons";
import { Icon } from "../Shared/Icon";
import { ChunkedRunDialog } from "../List/ChunkedRunDialog";
import { EDIT_CHUNK_SIZE, notFound } from "../List/chunkRunner";
import { IndeterminateCheckbox } from "../Shared/IndeterminateCheckbox";
import { BulkUpdateFormGroup, BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { BulkUpdateDateInput } from "../Shared/DateInput";
import { getDateError } from "src/utils/yup";
import { sceneLockableFields } from "src/components/Scenes/lockableFields";

interface IListOperationProps {
  selected: GQL.SlimSceneDataFragment[];
  onClose: (applied: boolean) => void;
  // Only the ids of the selected scenes are loaded, so their current values
  // aren't shown, and the edit is sent in parts.
  idsOnly?: boolean;
}

const noAggregate: {
  state: Partial<GQL.BulkSceneUpdateInput>;
  tagIds: string[];
  performerIds: string[];
  groupIds: string[];
} = {
  state: {},
  tagIds: [],
  performerIds: [],
  groupIds: [],
};

const sceneFields = [
  "favorite",
  "code",
  "rating100",
  "details",
  "organized",
  "director",
  "date",
  "production_date",
];

// lockable scene fields set by a single bulk input
const lockableInputFields = [
  GQL.SceneLockableField.Code,
  GQL.SceneLockableField.Details,
  GQL.SceneLockableField.Director,
  GQL.SceneLockableField.Date,
  GQL.SceneLockableField.ProductionDate,
  GQL.SceneLockableField.Studio,
];

function idsChanged(ids: GQL.BulkUpdateIds) {
  return ids.mode === GQL.BulkUpdateIdMode.Set || !!ids.ids?.length;
}

export const EditScenesDialog: React.FC<IListOperationProps> = (
  props: IListOperationProps
) => {
  const intl = useIntl();
  const isAdmin = useIsAdmin();
  const Toast = useToast();

  const [updateInput, setUpdateInput] = useState<GQL.BulkSceneUpdateInput>({
    ids: props.selected.map((scene) => {
      return scene.id;
    }),
  });

  const [dateError, setDateError] = useState<string | undefined>();
  const [productionDateError, setProductionDateError] = useState<
    string | undefined
  >();

  const [performerIds, setPerformerIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });
  const [tagIds, setTagIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });
  const [groupIds, setGroupIds] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });

  const idsOnly = !!props.idsOnly;
  const count = props.selected.length;
  const unsetDisabled = count < 2;

  // what the rating is without values to compare with: changed or not
  const [ratingChanged, setRatingChanged] = useState(false);
  // the edit, once it is applied in parts
  const [runInput, setRunInput] = useState<GQL.BulkSceneUpdateInput>();

  const [updateScenes] = useBulkSceneUpdate();

  // Network state
  const [isUpdating, setIsUpdating] = useState(false);

  const aggregateState = useMemo(() => {
    if (idsOnly) return noAggregate;
    const updateState: Partial<GQL.BulkSceneUpdateInput> = {};
    const state = props.selected;
    updateState.studio_id = getAggregateStudioId(props.selected);
    const updateTagIds = getAggregateTagIds(props.selected);
    const updatePerformerIds = getAggregatePerformerIds(props.selected);
    const updateGroupIds = getAggregateGroupIds(props.selected);
    let first = true;

    state.forEach((scene: GQL.SlimSceneDataFragment) => {
      getAggregateStateObject(updateState, scene, sceneFields, first);
      first = false;
    });

    return {
      state: updateState,
      tagIds: updateTagIds,
      performerIds: updatePerformerIds,
      groupIds: updateGroupIds,
    };
  }, [props.selected, idsOnly]);

  // update initial state from aggregate
  useEffect(() => {
    setUpdateInput((current) => ({ ...current, ...aggregateState.state }));
  }, [aggregateState]);

  useEffect(() => {
    setDateError(getDateError(updateInput.date ?? "", intl));
  }, [updateInput.date, intl]);

  useEffect(() => {
    setProductionDateError(
      getDateError(updateInput.production_date ?? "", intl)
    );
  }, [updateInput.production_date, intl]);

  // changed fields that are locked on some selected scenes, which the
  // backend skips for those scenes
  const changedLockedFields = useMemo(() => {
    // which scenes have locked fields isn't known
    if (idsOnly) return [];
    const changed = lockableInputFields.filter((field) => {
      // these input keys are shared by the bulk update input
      const key = sceneLockableFields[field]
        .inputKey as keyof GQL.BulkSceneUpdateInput;
      return (
        updateInput[key] !== undefined &&
        updateInput[key] !== aggregateState.state[key]
      );
    });
    if (idsChanged(performerIds))
      changed.push(GQL.SceneLockableField.Performers);
    if (idsChanged(tagIds)) changed.push(GQL.SceneLockableField.Tags);
    if (idsChanged(groupIds)) changed.push(GQL.SceneLockableField.Groups);
    return changed;
  }, [updateInput, aggregateState, performerIds, tagIds, groupIds, idsOnly]);

  // number of selected scenes where a changed field is locked
  const lockedSceneCount = useMemo(
    () =>
      changedLockedFields.length === 0
        ? 0
        : props.selected.filter((s) =>
            s.locked_fields.some((f) => changedLockedFields.includes(f))
          ).length,
    [changedLockedFields, props.selected]
  );

  function skippedMessages() {
    return changedLockedFields.flatMap((field) => {
      const count = props.selected.filter((s) =>
        s.locked_fields.includes(field)
      ).length;
      if (count === 0) return [];
      return intl.formatMessage(
        { id: "toast.scenes_skipped_locked" },
        {
          count,
          field: intl.formatMessage({
            id: sceneLockableFields[field].messageID,
          }),
        }
      );
    });
  }

  function setUpdateField(input: Partial<GQL.BulkSceneUpdateInput>) {
    setUpdateInput((current) => ({ ...current, ...input }));
  }

  function getSceneInput(): GQL.BulkSceneUpdateInput {
    const sceneInput: GQL.BulkSceneUpdateInput = {
      ...updateInput,
      tag_ids: tagIds,
      performer_ids: performerIds,
      group_ids: groupIds,
    };

    // we don't have unset functionality for the rating star control
    // so need to determine if we are setting a rating or not
    sceneInput.rating100 = idsOnly
      ? ratingChanged
        ? (updateInput.rating100 ?? null)
        : undefined
      : getAggregateInputValue(
          updateInput.rating100,
          aggregateState.state.rating100
        );

    // organized may only be changed by administrators
    if (!isAdmin) {
      sceneInput.organized = undefined;
    }

    return sceneInput;
  }

  async function onSave() {
    if (idsOnly) {
      setRunInput(getSceneInput());
      return;
    }

    setIsUpdating(true);
    try {
      await updateScenes({ variables: { input: getSceneInput() } });
      const updated = intl.formatMessage(
        { id: "toast.updated_entity" },
        { entity: intl.formatMessage({ id: "scenes" }).toLocaleLowerCase() }
      );
      const skipped = skippedMessages();
      if (skipped.length > 0) {
        // one toast is shown at a time, so the notice goes in the same toast
        Toast.toast({
          variant: "warning",
          content: [updated, ...skipped].join(". "),
          delay: 5000,
        });
      } else {
        Toast.success(updated);
      }
      props.onClose(true);
    } catch (e) {
      Toast.error(e);
    }
    setIsUpdating(false);
  }

  const header = intl.formatMessage(
    { id: "dialogs.edit_entity_count_title" },
    {
      count: props?.selected?.length ?? 1,
      singularEntity: intl.formatMessage({ id: "scene" }),
      pluralEntity: intl.formatMessage({ id: "scenes" }),
    }
  );
  const pluralEntity = intl.formatMessage({ id: "scenes" }).toLocaleLowerCase();

  // Overwrite replaces the values of every scene, which aren't shown
  function renderSetWarning(ids: GQL.BulkUpdateIds, field: string) {
    if (!idsOnly || ids.mode !== GQL.BulkUpdateIdMode.Set) return;
    return (
      <Form.Text className="text-warning">
        {intl.formatMessage(
          { id: "dialogs.bulk_edit_set_replaces" },
          {
            field: intl.formatMessage({ id: field }).toLocaleLowerCase(),
            count,
            entity: pluralEntity,
          }
        )}
      </Form.Text>
    );
  }

  function renderRating() {
    const rating = (
      <RatingSystem
        value={updateInput.rating100}
        onSetRating={(value) => {
          setUpdateField({ rating100: value ?? undefined });
          setRatingChanged(true);
        }}
        disabled={isUpdating}
      />
    );
    if (!idsOnly) return rating;

    // as the text fields show it
    const state = !ratingChanged
      ? "existing_value"
      : updateInput.rating100 === undefined
        ? "empty_value"
        : undefined;
    return (
      <div className="d-flex align-items-center bulk-update-rating">
        {rating}
        {state && (
          <span className="text-muted ml-2">
            {`<${intl.formatMessage({ id: state })}>`}
          </span>
        )}
        {ratingChanged && (
          <Button
            variant="secondary"
            size="sm"
            className="ml-2"
            onClick={() => {
              setUpdateField({ rating100: undefined });
              setRatingChanged(false);
            }}
            title={intl.formatMessage({ id: "actions.unset" })}
          >
            <Icon icon={faBan} />
          </Button>
        )}
      </div>
    );
  }

  function render() {
    if (runInput) {
      return (
        <ChunkedRunDialog
          header={header}
          icon={faPencilAlt}
          ids={runInput.ids ?? []}
          apply={(ids) => mutateBulkSceneUpdateIDs({ ...runInput, ids })}
          chunkSize={EDIT_CHUNK_SIZE}
          isMissing={notFound("scene")}
          pluralEntity={pluralEntity}
          onDone={() => evictUpdatedScenes(runInput.ids ?? [])}
          onClose={props.onClose}
        />
      );
    }

    return (
      <ModalComponent
        show
        icon={faPencilAlt}
        header={header}
        accept={{
          onClick: onSave,
          text: idsOnly
            ? intl.formatMessage(
                { id: "actions.apply_to_count" },
                { count, entity: pluralEntity }
              )
            : intl.formatMessage({ id: "actions.apply" }),
        }}
        disabled={isUpdating || !!dateError || !!productionDateError}
        cancel={{
          onClick: () => props.onClose(false),
          text: intl.formatMessage({ id: "actions.cancel" }),
          variant: "secondary",
        }}
        isRunning={isUpdating}
      >
        {lockedSceneCount > 0 && (
          <Alert variant="warning">
            {intl.formatMessage(
              { id: "dialogs.bulk_edit_locked_fields_warning" },
              { count: lockedSceneCount }
            )}
          </Alert>
        )}
        {idsOnly && (
          <Alert variant="info">
            {intl.formatMessage(
              { id: "dialogs.bulk_edit_ids_only" },
              { count, entity: pluralEntity }
            )}
          </Alert>
        )}
        <Form>
          <Form.Group controlId="favorite">
            <IndeterminateCheckbox
              setChecked={(checked) => setUpdateField({ favorite: checked })}
              checked={updateInput.favorite ?? undefined}
              label={intl.formatMessage({ id: "favourite" })}
            />
          </Form.Group>
          <BulkUpdateFormGroup name="rating">
            {renderRating()}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="scene_code">
            <BulkUpdateTextInput
              value={updateInput.code}
              valueChanged={(newValue) => setUpdateField({ code: newValue })}
              unsetDisabled={unsetDisabled}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="date">
            <BulkUpdateDateInput
              value={updateInput.date}
              valueChanged={(newValue) => setUpdateField({ date: newValue })}
              unsetDisabled={unsetDisabled}
              error={dateError}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="production_date">
            <BulkUpdateDateInput
              value={updateInput.production_date}
              valueChanged={(newValue) =>
                setUpdateField({ production_date: newValue })
              }
              unsetDisabled={unsetDisabled}
              error={productionDateError}
            />
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="director">
            <BulkUpdateTextInput
              value={updateInput.director}
              valueChanged={(newValue) =>
                setUpdateField({ director: newValue })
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
            {renderSetWarning(performerIds, "performers")}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="groups" inline={false}>
            <MultiSet
              type={"groups"}
              disabled={isUpdating}
              onUpdate={(itemIDs) => {
                setGroupIds((c) => ({ ...c, ids: itemIDs }));
              }}
              onSetMode={(newMode) => {
                setGroupIds((c) => ({ ...c, mode: newMode }));
              }}
              ids={groupIds.ids ?? []}
              existingIds={aggregateState.groupIds}
              mode={groupIds.mode}
              menuPortalTarget={document.body}
            />
            {renderSetWarning(groupIds, "groups")}
          </BulkUpdateFormGroup>

          <BulkUpdateFormGroup name="tags" inline={false}>
            <MultiSet
              type={"tags"}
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
            {renderSetWarning(tagIds, "tags")}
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
