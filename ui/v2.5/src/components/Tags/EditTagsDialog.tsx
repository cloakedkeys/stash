import React, { useEffect, useState } from "react";
import { Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import {
  evictUpdatedTags,
  mutateBulkTagUpdateIDs,
  useBulkTagUpdate,
} from "src/core/StashService";
import { useIdsOnlyEdit } from "../List/idsOnlyEdit";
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
import { TagAppliesToInput, TagColorInput } from "./TagAppearanceInput";

function Tags(props: {
  isUpdating: boolean;
  controlId: string;
  messageId: string;
  existingTagIds: string[] | undefined;
  tagIDs: GQL.BulkUpdateIds;
  setTagIDs: (value: React.SetStateAction<GQL.BulkUpdateIds>) => void;
  warning?: React.ReactNode;
}) {
  const {
    isUpdating,
    controlId,
    messageId,
    existingTagIds,
    tagIDs,
    setTagIDs,
  } = props;

  return (
    <Form.Group controlId={controlId}>
      <Form.Label>
        <FormattedMessage id={messageId} />
      </Form.Label>
      <MultiSet
        type="tags"
        disabled={isUpdating}
        onUpdate={(itemIDs) =>
          setTagIDs((existing) => ({ ...existing, ids: itemIDs }))
        }
        onSetMode={(newMode) =>
          setTagIDs((existing) => ({ ...existing, mode: newMode }))
        }
        existingIds={existingTagIds ?? []}
        ids={tagIDs.ids ?? []}
        mode={tagIDs.mode}
        menuPortalTarget={document.body}
      />
      {props.warning}
    </Form.Group>
  );
}

interface IListOperationProps {
  selected: (GQL.TagDataFragment | GQL.TagListDataFragment)[];
  onClose: (applied: boolean) => void;
  // Only the ids of the selected items are loaded, so their current values
  // aren't shown, and the edit is sent in parts.
  idsOnly?: boolean;
}

const tagFields = [
  "favorite",
  "description",
  "ignore_auto_tag",
  "hide_from_pickers",
  "organized",
];

/** A field that only changes if it's ticked. */
const ChangeField: React.FC<
  React.PropsWithChildren<{
    id: string;
    messageID: string;
    active: boolean;
    setActive: (active: boolean) => void;
  }>
> = ({ id, messageID, active, setActive, children }) => (
  <Form.Group>
    <Form.Check
      id={id}
      label={<FormattedMessage id={messageID} />}
      checked={active}
      onChange={() => setActive(!active)}
    />
    {active && <div className="ml-4 mt-2">{children}</div>}
  </Form.Group>
);

// what the current values are worked out from when only ids are loaded
const noItems: never[] = [];

export const EditTagsDialog: React.FC<IListOperationProps> = (
  props: IListOperationProps
) => {
  const intl = useIntl();
  const isAdmin = useIsAdmin();
  const Toast = useToast();

  const [parentTagIDs, setParentTagIDs_] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });

  function setParentTagIDs(value: React.SetStateAction<GQL.BulkUpdateIds>) {
    console.log(value);
    setParentTagIDs_(value);
  }

  const [existingParentTagIds, setExistingParentTagIds] = useState<string[]>();

  const [childTagIDs, setChildTagIDs] = useState<GQL.BulkUpdateIds>({
    mode: GQL.BulkUpdateIdMode.Add,
  });
  const [existingChildTagIds, setExistingChildTagIds] = useState<string[]>();

  const [aggregateState, setAggregateState] = useState<GQL.BulkTagUpdateInput>(
    {}
  );
  const [updateInput, setUpdateInput] = useState<GQL.BulkTagUpdateInput>({});
  // undefined leaves them as they are
  const [color, setColor] = useState<string>();
  const [appliesTo, setAppliesTo] = useState<GQL.TagObjectType[]>();

  const unsetDisabled = props.selected.length < 2;

  const edit = useIdsOnlyEdit({
    idsOnly: props.idsOnly,
    count: props.selected.length,
    singularId: "tag",
    pluralId: "tags",
    typeName: "tag",
    icon: faPencilAlt,
    mutate: mutateBulkTagUpdateIDs,
    evict: evictUpdatedTags,
    onClose: props.onClose,
  });
  const { idsOnly } = edit;
  const loaded = idsOnly ? noItems : props.selected;

  const [updateTags] = useBulkTagUpdate(getTagInput());

  // Network state
  const [isUpdating, setIsUpdating] = useState(false);

  function setUpdateField(input: Partial<GQL.BulkTagUpdateInput>) {
    setUpdateInput({ ...updateInput, ...input });
  }

  function getTagInput(): GQL.BulkTagUpdateInput {
    const tagInput: GQL.BulkTagUpdateInput = {
      ids: props.selected.map((tag) => {
        return tag.id;
      }),
      ...omitUnchanged(updateInput, aggregateState, tagFields),
      color,
      applies_to: appliesTo,
      parent_ids: parentTagIDs,
      child_ids: childTagIDs,
    };

    // organized and ignore_auto_tag may only be changed by administrators
    if (!isAdmin) {
      tagInput.ignore_auto_tag = undefined;
      tagInput.organized = undefined;
    }

    return tagInput;
  }

  async function onSave() {
    if (idsOnly) {
      edit.start(getTagInput());
      return;
    }

    setIsUpdating(true);
    try {
      await updateTags();
      Toast.success(
        intl.formatMessage(
          { id: "toast.updated_entity" },
          {
            entity: intl.formatMessage({ id: "tags" }).toLocaleLowerCase(),
          }
        )
      );
      props.onClose(true);
    } catch (e) {
      Toast.error(e);
    }
    setIsUpdating(false);
  }

  useEffect(() => {
    const updateState: GQL.BulkTagUpdateInput = {};

    const state = loaded;
    let updateParentTagIds: string[] = [];
    let updateChildTagIds: string[] = [];
    let first = true;

    state.forEach((tag: GQL.TagDataFragment | GQL.TagListDataFragment) => {
      getAggregateStateObject(updateState, tag, tagFields, first);

      const thisParents = (tag.parents ?? []).map((t) => t.id).sort();
      updateParentTagIds =
        getAggregateState(updateParentTagIds, thisParents, first) ?? [];

      const thisChildren = (tag.children ?? []).map((t) => t.id).sort();
      updateChildTagIds =
        getAggregateState(updateChildTagIds, thisChildren, first) ?? [];

      first = false;
    });

    setExistingParentTagIds(updateParentTagIds);
    setExistingChildTagIds(updateChildTagIds);
    setAggregateState(updateState);
    setUpdateInput(updateState);
  }, [loaded]);

  if (edit.runDialog) return edit.runDialog;

  return (
    <ModalComponent
      dialogClassName="edit-tags-dialog"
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
        <Form.Group controlId="favorite">
          <IndeterminateCheckbox
            setChecked={(checked) => setUpdateField({ favorite: checked })}
            checked={updateInput.favorite ?? undefined}
            label={intl.formatMessage({ id: "favourite" })}
          />
        </Form.Group>

        <BulkUpdateFormGroup name="description" inline={false}>
          <BulkUpdateTextInput
            value={updateInput.description}
            valueChanged={(newValue) =>
              setUpdateField({ description: newValue })
            }
            unsetDisabled={unsetDisabled}
            as="textarea"
          />
        </BulkUpdateFormGroup>

        <Tags
          isUpdating={isUpdating}
          controlId="parent-tags"
          messageId="parent_tags"
          existingTagIds={existingParentTagIds}
          tagIDs={parentTagIDs}
          setTagIDs={setParentTagIDs}
          warning={edit.setWarning(parentTagIDs.mode, "parent_tags")}
        />

        <Tags
          isUpdating={isUpdating}
          controlId="sub-tags"
          messageId="sub_tags"
          existingTagIds={existingChildTagIds}
          tagIDs={childTagIDs}
          setTagIDs={setChildTagIDs}
          warning={edit.setWarning(childTagIDs.mode, "sub_tags")}
        />

        <ChangeField
          id="change-tag-color"
          messageID="tag_applies_to.change_color"
          active={color !== undefined}
          setActive={(active) => setColor(active ? "" : undefined)}
        >
          <TagColorInput value={color ?? ""} onChange={setColor} />
        </ChangeField>

        <ChangeField
          id="change-tag-applies-to"
          messageID="tag_applies_to.change"
          active={appliesTo !== undefined}
          setActive={(active) => setAppliesTo(active ? [] : undefined)}
        >
          <TagAppliesToInput value={appliesTo ?? []} onChange={setAppliesTo} />
        </ChangeField>

        <Form.Group controlId="hide-from-pickers">
          <IndeterminateCheckbox
            label={intl.formatMessage({ id: "hide_from_pickers" })}
            setChecked={(checked) =>
              setUpdateField({ hide_from_pickers: checked })
            }
            checked={updateInput.hide_from_pickers ?? undefined}
          />
        </Form.Group>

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
};
