import { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { faBan } from "@fortawesome/free-solid-svg-icons";
import React, { useState } from "react";
import { Alert, Button, Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import { getAggregateInputValue } from "src/utils/bulkUpdate";
import { Icon } from "../Shared/Icon";
import { RatingSystem } from "../Shared/Rating/RatingSystem";
import { ChunkedRunDialog } from "./ChunkedRunDialog";
import { EDIT_CHUNK_SIZE, notFound } from "./chunkRunner";

/**
 * What a bulk edit dialog needs when only the ids of the selected items are
 * loaded: no current values are shown, and the edit is sent in parts. Without
 * idsOnly the dialog works as it always did.
 */
export function useIdsOnlyEdit<I extends { ids?: string[] | null }>({
  idsOnly: idsOnlyProp,
  count,
  singularId,
  pluralId,
  typeName,
  icon,
  mutate,
  evict,
  onClose,
}: {
  idsOnly?: boolean;
  count: number;
  /** message ids of the item's name: "scene", "scenes" */
  singularId: string;
  pluralId: string;
  /** as the server names it in "scene with id 1 not found" */
  typeName: string;
  icon: IconDefinition;
  /** sends one part, with the lean Bulk...UpdateIDs mutation */
  mutate: (input: I) => Promise<unknown>;
  /** drops the edited items from the cache, at the end */
  evict: (ids: string[]) => void;
  onClose: (applied: boolean) => void;
}) {
  const intl = useIntl();
  const idsOnly = !!idsOnlyProp;

  // what the rating is without values to compare with: changed or not
  const [ratingChanged, setRatingChanged] = useState(false);
  // the edit, once it is applied in parts
  const [runInput, setRunInput] = useState<I>();

  const pluralEntity = intl.formatMessage({ id: pluralId }).toLocaleLowerCase();
  const header = intl.formatMessage(
    { id: "dialogs.edit_entity_count_title" },
    {
      count,
      singularEntity: intl.formatMessage({ id: singularId }),
      pluralEntity: intl.formatMessage({ id: pluralId }),
    }
  );

  return {
    idsOnly,
    header,
    applyText: idsOnly
      ? intl.formatMessage(
          { id: "actions.apply_to_count" },
          { count, entity: pluralEntity }
        )
      : intl.formatMessage({ id: "actions.apply" }),

    /** the note at the top of the dialog */
    note(extra?: string) {
      if (!idsOnly) return;
      return (
        <Alert variant="info">
          {intl.formatMessage(
            { id: "dialogs.bulk_edit_ids_only" },
            { count, entity: pluralEntity }
          )}
          {extra && ` ${extra}`}
        </Alert>
      );
    },

    /** Overwrite replaces the values of every item, which aren't shown */
    setWarning(mode: GQL.BulkUpdateIdMode | undefined, fieldId: string) {
      if (!idsOnly || mode !== GQL.BulkUpdateIdMode.Set) return;
      return (
        <Form.Text className="text-warning">
          {intl.formatMessage(
            { id: "dialogs.bulk_edit_set_replaces" },
            {
              field: intl.formatMessage({ id: fieldId }).toLocaleLowerCase(),
              count,
              entity: pluralEntity,
            }
          )}
        </Form.Text>
      );
    },

    ratingChanged,
    setRatingChanged,
    /** the rating to send */
    ratingInput(
      value: number | null | undefined,
      aggregate: number | null | undefined
    ) {
      if (!idsOnly) return getAggregateInputValue(value, aggregate);
      return ratingChanged ? (value ?? null) : undefined;
    },

    /** applies the input in parts, if only the ids are loaded */
    start(input: I) {
      setRunInput(input);
    },

    /** the progress dialog, which replaces the edit dialog once started */
    runDialog: runInput ? (
      <ChunkedRunDialog
        header={header}
        icon={icon}
        ids={runInput.ids ?? []}
        apply={(ids) => mutate({ ...runInput, ids })}
        chunkSize={EDIT_CHUNK_SIZE}
        isMissing={notFound(typeName)}
        pluralEntity={pluralEntity}
        onDone={() => evict(runInput.ids ?? [])}
        onClose={onClose}
      />
    ) : undefined,
  };
}

/**
 * The rating of a bulk edit. When only ids are loaded, "no change" is a state
 * of its own, as the text fields show it, and Unset goes back to it.
 */
export const BulkUpdateRating: React.FC<{
  value: number | null | undefined;
  idsOnly: boolean;
  changed: boolean;
  disabled?: boolean;
  onSetRating: (value: number | undefined) => void;
  onUnset: () => void;
}> = ({ value, idsOnly, changed, disabled, onSetRating, onUnset }) => {
  const intl = useIntl();
  const rating = (
    <RatingSystem
      value={value}
      onSetRating={(v) => onSetRating(v ?? undefined)}
      disabled={disabled}
    />
  );
  if (!idsOnly) return rating;

  const state = !changed
    ? "existing_value"
    : value === undefined || value === null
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
      {changed && (
        <Button
          variant="secondary"
          size="sm"
          className="ml-2"
          onClick={onUnset}
          title={intl.formatMessage({ id: "actions.unset" })}
        >
          <Icon icon={faBan} />
        </Button>
      )}
    </div>
  );
};
