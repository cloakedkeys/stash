import { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import React, { useEffect, useRef, useState } from "react";
import { Button, ProgressBar } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { ModalComponent } from "../Shared/Modal";
import { IChunkResult, runInChunks } from "./chunkRunner";

/** What was applied, skipped and failed, at the end of a run. */
export const ChunkedRunSummary: React.FC<{
  result: IChunkResult;
  /** the items, in lower case: "scenes" */
  pluralEntity: string;
  /** whether the run deleted the items, rather than changed them */
  deleting?: boolean;
}> = ({ result, pluralEntity, deleting }) => {
  const { total, applied, missing, failed, stopped, error, unanswered } =
    result;
  const prefix = deleting ? "list.chunks.delete." : "list.chunks.";
  return (
    <div className="chunked-run-result">
      <p>
        <FormattedMessage
          id={`${prefix}applied`}
          values={{ total, applied, entity: pluralEntity }}
        />
      </p>
      {missing.length > 0 && (
        <p>
          <FormattedMessage
            id="list.chunks.missing"
            values={{ count: missing.length }}
          />
        </p>
      )}
      {stopped && (
        <p>
          {unanswered ? (
            <FormattedMessage
              id={`${prefix}stopped_unreachable`}
              values={{ error, count: unanswered }}
            />
          ) : error ? (
            <FormattedMessage
              id={`${prefix}stopped_error`}
              values={{ error }}
            />
          ) : (
            <FormattedMessage id={`${prefix}stopped`} />
          )}
        </p>
      )}
      {failed.length > 0 && (
        <>
          <p className="mb-1">
            <FormattedMessage
              id="list.chunks.failed"
              values={{ count: failed.length }}
            />
          </p>
          <ul className="chunked-run-failed">
            {failed.map((f) => (
              <li key={f.id}>
                <FormattedMessage
                  id="list.chunks.failed_item"
                  values={{ id: f.id, error: f.error }}
                />
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
};

interface IChunkedRunDialog {
  header: string;
  icon?: IconDefinition;
  ids: string[];
  apply: (ids: string[]) => Promise<unknown>;
  chunkSize: number;
  isMissing?: (id: string, e: unknown) => boolean;
  /** the items, in lower case: "scenes" */
  pluralEntity: string;
  /** whether the run deletes the items, rather than changes them */
  deleting?: boolean;
  /** called once when the run has ended, however it ended */
  onDone?: (result: IChunkResult) => void;
  onClose: (applied: boolean) => void;
}

/**
 * Applies an action to many items a part at a time, shows how far it got, and
 * at the end what was applied, skipped and failed.
 */
export const ChunkedRunDialog: React.FC<IChunkedRunDialog> = ({
  header,
  icon,
  ids,
  apply,
  chunkSize,
  isMissing,
  pluralEntity,
  deleting,
  onDone,
  onClose,
}) => {
  const intl = useIntl();
  const [done, setDone] = useState(0);
  const [stopping, setStopping] = useState(false);
  const [result, setResult] = useState<IChunkResult>();

  const stopped = useRef(false);
  const started = useRef(false);
  // the props of the first render are the ones that run
  const run = useRef({ ids, apply, chunkSize, isMissing, onDone });

  useEffect(() => {
    stopped.current = false;
    if (!started.current) {
      started.current = true;
      const r = run.current;
      runInChunks(r.ids, r.apply, {
        chunkSize: r.chunkSize,
        isMissing: r.isMissing,
        onProgress: setDone,
        isStopped: () => stopped.current,
      }).then((ended) => {
        setResult(ended);
        r.onDone?.(ended);
      });
    }
    // leaving the page stops the run after the current part
    return () => {
      stopped.current = true;
    };
  }, []);

  function stop() {
    stopped.current = true;
    setStopping(true);
  }

  const total = ids.length;

  function close() {
    if (result) onClose(result.applied > 0);
  }

  function renderProgress() {
    return (
      <>
        <ProgressBar
          animated
          now={total > 0 ? (done / total) * 100 : 100}
          aria-label={intl.formatMessage({ id: "list.chunks.progress_label" })}
        />
        <p className="mt-2 mb-0">
          <FormattedMessage
            id="list.chunks.progress"
            values={{ done, total, entity: pluralEntity }}
          />
          {stopping && (
            <>
              {" "}
              <FormattedMessage id="list.chunks.stopping" />
            </>
          )}
        </p>
      </>
    );
  }

  return (
    <ModalComponent
      show
      icon={icon}
      header={header}
      footerButtons={
        !result && (
          <Button variant="danger" onClick={stop} disabled={stopping}>
            <FormattedMessage id="actions.stop" />
          </Button>
        )
      }
      // closes once the run has ended, also by Esc
      accept={{
        text: intl.formatMessage({ id: "actions.close" }),
        onClick: close,
      }}
      onHide={result ? close : undefined}
      disabled={!result}
    >
      {result ? (
        <ChunkedRunSummary
          result={result}
          pluralEntity={pluralEntity}
          deleting={deleting}
        />
      ) : (
        renderProgress()
      )}
    </ModalComponent>
  );
};
