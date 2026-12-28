import { faTrashAlt } from "@fortawesome/free-solid-svg-icons";
import React, { useEffect, useRef, useState } from "react";
import { Alert, Form, Spinner } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { ChunkedRunDialog } from "./ChunkedRunDialog";
import { DELETE_CHUNK_SIZE, errorMessage, notFound } from "./chunkRunner";

/** How many file paths a delete of more items than are loaded lists. */
export const FIRST_PATHS = 10;

export interface IFirstPaths {
  paths: string[];
  /** how many items all of whose files are in paths */
  listed: number;
}

/**
 * Loads the files of the first items, one request each, and takes up to
 * FIRST_PATHS of their paths. An item that no longer exists has none.
 */
export async function loadFirstPaths(
  ids: string[],
  loadPaths: (id: string) => Promise<string[] | undefined>
): Promise<IFirstPaths> {
  const found = await Promise.all(
    ids.slice(0, FIRST_PATHS).map((id) => loadPaths(id))
  );
  const paths: string[] = [];
  let listed = 0;
  for (const itemPaths of found) {
    const more = itemPaths ?? [];
    if (paths.length + more.length > FIRST_PATHS) {
      paths.push(...more.slice(0, FIRST_PATHS - paths.length));
      break;
    }
    paths.push(...more);
    listed++;
  }
  return { paths, listed };
}

/**
 * Whether the user typed the number of items: "12345", or as it is shown,
 * "12,345" or "12 345". Anything else is refused.
 */
export function isTypedCount(typed: string, count: number) {
  const text = typed.trim();
  // a separator only between groups of three digits
  if (!/^\d{1,3}(?:[\s,.'\u2019\u00a0\u202f]?\d{3})*$/.test(text)) return false;
  return text.replace(/\D/g, "") === String(count);
}

/**
 * What a delete dialog that can remove files needs when only the ids of the
 * selected items are loaded: the number to type before Delete works, the
 * paths of the first files, and the delete sent in parts. Without idsOnly the
 * dialog works as it always did.
 */
export function useIdsOnlyDelete<I extends { ids: string[] }>({
  idsOnly: idsOnlyProp,
  ids,
  header,
  singularEntity,
  pluralEntity,
  typeName,
  loadPaths,
  mutate,
  evict,
  onClose,
}: {
  idsOnly?: boolean;
  ids: string[];
  header: string;
  /** an item and the items, in lower case: "scene", "scenes" */
  singularEntity: string;
  pluralEntity: string;
  /** as the server names it in "scene with id 1 not found" */
  typeName: string;
  /** the paths of the files deleting an item removes; none if it's gone */
  loadPaths: (id: string) => Promise<string[] | undefined>;
  /** sends one part */
  mutate: (input: I) => Promise<unknown>;
  /** drops the deleted items from the cache, at the end */
  evict: (ids: string[]) => void;
  onClose: (applied: boolean) => void;
}) {
  const intl = useIntl();
  const idsOnly = !!idsOnlyProp;
  const count = ids.length;

  const [typed, setTyped] = useState("");
  const [firstPaths, setFirstPaths] = useState<IFirstPaths>();
  const [pathsError, setPathsError] = useState<string>();
  // the delete, once it is sent in parts
  const [runInput, setRunInput] = useState<I>();

  // the first render's, as the run takes them
  const first = useRef({ ids, loadPaths });
  useEffect(() => {
    if (!idsOnly) return;
    let current = true;
    const { ids: firstIds, loadPaths: load } = first.current;
    loadFirstPaths(firstIds, load).then(
      (loaded) => current && setFirstPaths(loaded),
      (e) => current && setPathsError(errorMessage(e))
    );
    return () => {
      current = false;
    };
  }, [idsOnly]);

  return {
    idsOnly,
    /** whether Delete can be pressed */
    confirmed: !idsOnly || isTypedCount(typed, count),
    deleteText: idsOnly
      ? intl.formatMessage(
          { id: "actions.delete_count" },
          { count, singularEntity, pluralEntity }
        )
      : intl.formatMessage({ id: "actions.delete" }),

    /** the count, and the field to type it in */
    confirmation() {
      if (!idsOnly) return;
      return (
        <Form.Group className="delete-type-count">
          <Alert variant="warning">
            <FormattedMessage
              id="dialogs.delete_ids_only"
              values={{
                count,
                singularEntity,
                pluralEntity,
                size: DELETE_CHUNK_SIZE,
              }}
            />
          </Alert>
          <Form.Label htmlFor="delete-type-count">
            <FormattedMessage
              id="dialogs.delete_type_count"
              values={{ count }}
            />
          </Form.Label>
          <Form.Control
            id="delete-type-count"
            className="text-input"
            inputMode="numeric"
            autoComplete="off"
            value={typed}
            isValid={typed !== "" && isTypedCount(typed, count)}
            aria-label={intl.formatMessage({
              id: "dialogs.delete_type_count_label",
            })}
            onChange={(e) => setTyped(e.currentTarget.value)}
          />
        </Form.Group>
      );
    },

    /** the files of the first items, in place of the files of all of them */
    files(deleteAlertId: string, extra?: React.ReactNode) {
      if (!idsOnly) return;
      let list: React.ReactNode;
      if (pathsError) {
        list = (
          <p>
            <FormattedMessage
              id="dialogs.delete_ids_only_paths_error"
              values={{ error: pathsError }}
            />
          </p>
        );
      } else if (!firstPaths) {
        list = <Spinner animation="border" size="sm" />;
      } else {
        const more = count - firstPaths.listed;
        list = (
          <ul>
            {firstPaths.paths.map((p) => (
              <li key={p}>{p}</li>
            ))}
            {more > 0 && (
              <FormattedMessage
                id="dialogs.delete_ids_only_more"
                values={{ count: more, singularEntity, pluralEntity }}
              />
            )}
            {extra}
          </ul>
        );
      }
      return (
        <div className="delete-dialog alert alert-danger text-break">
          <p className="font-weight-bold">
            <FormattedMessage
              id={deleteAlertId}
              values={{
                count,
                singularEntity: intl.formatMessage({ id: "file" }),
                pluralEntity: intl.formatMessage({ id: "files" }),
              }}
            />
          </p>
          {list}
        </div>
      );
    },

    /** sends the delete in parts, if only the ids are loaded */
    start(input: I) {
      if (isTypedCount(typed, count)) setRunInput(input);
    },

    /** the progress dialog, which replaces the delete dialog once started */
    runDialog: runInput ? (
      <ChunkedRunDialog
        header={header}
        icon={faTrashAlt}
        ids={runInput.ids}
        apply={(part) => mutate({ ...runInput, ids: part })}
        chunkSize={DELETE_CHUNK_SIZE}
        isMissing={notFound(typeName)}
        pluralEntity={pluralEntity}
        deleting
        onDone={() => evict(runInput.ids)}
        onClose={onClose}
      />
    ) : undefined,
  };
}
