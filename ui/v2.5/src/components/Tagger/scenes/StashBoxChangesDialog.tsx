import React, { useState } from "react";
import { Form, ProgressBar } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import { faSync } from "@fortawesome/free-solid-svg-icons";
import * as GQL from "src/core/generated-graphql";
import {
  mutateStashBoxSceneChangesJob,
  mutateStopStashBoxSceneChangesJob,
  queryStashBoxSceneChangesJobResult,
} from "src/core/StashService";
import { ModalComponent } from "src/components/Shared/Modal";
import { useConfigurationContext } from "src/hooks/Config";
import { useToast } from "src/hooks/Toast";
import { useMonitorJob } from "src/utils/job";

const defaultRequestsPerMinute = 240;

type Result = NonNullable<
  GQL.StashBoxSceneChangesJobResultQuery["stashBoxSceneChangesJobResult"]
>;

interface IProps {
  /** the titles of the selected scenes, by their id */
  titles: Map<string, string>;
  onClose: () => void;
}

/** Checks many scenes as a task, and then shows what needs attention. */
export const StashBoxChangesDialog: React.FC<IProps> = ({
  titles,
  onClose,
}) => {
  const intl = useIntl();
  const Toast = useToast();
  const { configuration } = useConfigurationContext();
  const boxes = configuration.general.stashBoxes;

  const [endpoint, setEndpoint] = useState(boxes[0]?.endpoint ?? "");
  const [jobID, setJobID] = useState<string>();
  const [result, setResult] = useState<Result>();
  const { job } = useMonitorJob(jobID, async () => {
    if (!jobID) return;
    try {
      const { data } = await queryStashBoxSceneChangesJobResult(jobID);
      const found = data.stashBoxSceneChangesJobResult ?? undefined;
      if (!found) {
        Toast.toast({
          content: intl.formatMessage({
            id: "component_tagger.changes.results_gone",
          }),
          variant: "warning",
        });
      }
      setResult(found);
    } catch (e) {
      Toast.error(e);
    } finally {
      setJobID(undefined);
    }
  });

  const perMinute =
    boxes.find((b) => b.endpoint === endpoint)?.max_requests_per_minute ||
    defaultRequestsPerMinute;

  async function start() {
    try {
      const { data } = await mutateStashBoxSceneChangesJob(endpoint, [
        ...titles.keys(),
      ]);
      setJobID(data?.stashBoxSceneChangesJob);
    } catch (e) {
      Toast.error(e);
    }
  }

  function renderResult(r: Result) {
    return (
      <>
        <p>
          <FormattedMessage
            id="component_tagger.changes.summary"
            values={{ checked: r.checked, found: r.results.length }}
          />
        </p>
        <ul className="list-unstyled stash-box-change-list">
          {r.results.map((c) => (
            <li key={`${c.scene_id}-${c.stash_id}`}>
              <Link to={`/scenes/${c.scene_id}`} target="_blank">
                {titles.get(c.scene_id) || `#${c.scene_id}`}
              </Link>
              {": "}
              <FormattedMessage
                id={`component_tagger.changes.${c.change.toLowerCase()}`}
                values={{
                  remote:
                    c.remote_updated_at && intl.formatDate(c.remote_updated_at),
                  error: c.error,
                }}
              />
            </li>
          ))}
        </ul>
      </>
    );
  }

  function renderStart() {
    return (
      <>
        <p>
          <FormattedMessage
            id="component_tagger.changes.start"
            values={{
              count: titles.size,
              minutes: Math.ceil(titles.size / perMinute),
            }}
          />
        </p>
        {boxes.length > 1 && (
          <Form.Control
            as="select"
            className="input-control"
            value={endpoint}
            onChange={(e) => setEndpoint(e.currentTarget.value)}
          >
            {boxes.map((b) => (
              <option key={b.endpoint} value={b.endpoint}>
                {b.name || b.endpoint}
              </option>
            ))}
          </Form.Control>
        )}
      </>
    );
  }

  const running = jobID !== undefined;
  const accept = result
    ? { onClick: onClose }
    : {
        text: intl.formatMessage({
          id: running ? "actions.stop" : "component_tagger.changes.check",
        }),
        variant: running ? "danger" : "primary",
        onClick: () => {
          if (jobID) {
            mutateStopStashBoxSceneChangesJob(jobID).catch((e) =>
              Toast.error(e)
            );
          } else start();
        },
      };

  return (
    <ModalComponent
      show
      icon={faSync}
      header={intl.formatMessage({ id: "component_tagger.changes.check" })}
      accept={accept}
      cancel={result ? undefined : { variant: "secondary", onClick: onClose }}
    >
      {result ? renderResult(result) : renderStart()}
      {running && (
        <>
          <ProgressBar
            className="mt-3"
            animated
            now={Math.max(0, (job?.progress ?? 0) * 100)}
          />
          <p className="text-muted mt-2">
            <FormattedMessage id="component_tagger.changes.keep_open" />
          </p>
        </>
      )}
    </ModalComponent>
  );
};
