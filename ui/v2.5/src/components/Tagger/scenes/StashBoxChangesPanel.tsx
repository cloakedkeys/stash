import React, { useRef, useState } from "react";
import { Button, Form } from "react-bootstrap";
import { FormattedDate, FormattedMessage } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import {
  queryStashBoxSceneChanges,
  useSceneUpdate,
} from "src/core/StashService";
import { ExternalLink } from "src/components/Shared/ExternalLink";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { useToast } from "src/hooks/Toast";
import { errorToString } from "src/utils";
import {
  currentChange,
  isUntrackedMatch,
  refreshedStashIDs,
} from "./stashBoxChanges";

export type ChangeFilter = "" | "CHANGED" | "DELETED";

type Results = Record<string, GQL.StashBoxSceneChangeResult>;

/** Checks scenes one after another, so that each result shows up at once. */
export function useStashBoxChanges(endpoint: string | undefined) {
  const Toast = useToast();
  const [checked, setChecked] = useState<{
    endpoint: string;
    results: Results;
  }>();
  const [progress, setProgress] = useState<{ done: number; total: number }>();
  const [filter, setFilter] = useState<ChangeFilter>("");
  const stopped = useRef(false);

  // only for the stash-box that was checked
  const results =
    checked && checked.endpoint === endpoint ? checked.results : undefined;

  async function check(scenes: GQL.SlimSceneDataFragment[]) {
    if (!endpoint || progress) return;
    const ids = scenes
      .filter((s) => s.stash_ids.some((i) => i.endpoint === endpoint))
      .map((s) => s.id);

    stopped.current = false;
    setFilter("");
    setChecked({ endpoint, results: {} });
    try {
      for (let done = 0; done < ids.length && !stopped.current; done++) {
        setProgress({ done, total: ids.length });
        const { data } = await queryStashBoxSceneChanges(endpoint, [ids[done]]);
        const [result] = data.stashBoxSceneChanges;
        if (!result) continue;
        setChecked((current) => ({
          endpoint,
          results: { ...current?.results, [result.scene_id]: result },
        }));
      }
    } catch (e) {
      Toast.error(errorToString(e));
    } finally {
      setProgress(undefined);
    }
  }

  function changeOf(scene: GQL.SlimSceneDataFragment) {
    const result = results?.[scene.id];
    return result && endpoint
      ? currentChange(result, endpoint, scene.stash_ids)
      : undefined;
  }

  return {
    results,
    progress,
    check,
    stop: () => {
      stopped.current = true;
    },
    filter,
    setFilter,
    isShown: (scene: GQL.SlimSceneDataFragment) =>
      !results || !filter || changeOf(scene) === filter,
  };
}

export const StashBoxChangesControls: React.FC<{
  changes: ReturnType<typeof useStashBoxChanges>;
  scenes: GQL.SlimSceneDataFragment[];
  disabled?: boolean;
}> = ({ changes, scenes, disabled }) => {
  const { progress, results, filter, setFilter } = changes;

  if (progress) {
    return (
      <Button className="ml-1" variant="danger" onClick={changes.stop}>
        <LoadingIndicator message="" inline small />{" "}
        <FormattedMessage id="actions.stop" /> ({progress.done}/{progress.total}
        )
      </Button>
    );
  }

  return (
    <>
      {results && (
        <Form.Control
          as="select"
          className="input-control ml-1 w-auto"
          value={filter}
          onChange={(e) => setFilter(e.currentTarget.value as ChangeFilter)}
        >
          {["", "CHANGED", "DELETED"].map((v) => (
            <FormattedMessage
              key={v}
              id={`component_tagger.changes.filter_${v.toLowerCase() || "all"}`}
            >
              {(text) => <option value={v}>{text}</option>}
            </FormattedMessage>
          ))}
        </Form.Control>
      )}
      <Button
        className="ml-1"
        disabled={disabled}
        onClick={() => changes.check(scenes)}
      >
        <FormattedMessage id="component_tagger.changes.check" />
      </Button>
    </>
  );
};

/** What the check found for one scene. */
export const StashBoxChange: React.FC<{
  scene: GQL.SlimSceneDataFragment;
  endpoint: string;
  result: GQL.StashBoxSceneChangeResult;
  onReview: (stashID: string) => void;
}> = ({ scene, endpoint, result, onReview }) => {
  const Toast = useToast();
  const [updateScene, { loading }] = useSceneUpdate();
  const change = currentChange(result, endpoint, scene.stash_ids);

  async function dismiss() {
    try {
      await updateScene({
        variables: {
          input: {
            id: scene.id,
            stash_ids: refreshedStashIDs(
              scene.stash_ids,
              endpoint,
              new Date().toISOString()
            ),
          },
        },
      });
    } catch (e) {
      Toast.error(e);
    }
  }

  if (!change) return null;

  const isWarning = change !== GQL.StashBoxSceneChange.Unchanged;
  return (
    <div
      className={`stash-box-change mt-2 ${isWarning ? "text-warning" : "text-muted"}`}
      data-change={change}
    >
      <FormattedMessage
        id={`component_tagger.changes.${change.toLowerCase()}`}
        values={{
          remote: result.remote_updated_at && (
            <FormattedDate value={result.remote_updated_at} />
          ),
          error: result.error,
        }}
      />{" "}
      {change === GQL.StashBoxSceneChange.Changed && (
        <>
          <FormattedMessage
            id={
              isUntrackedMatch(result.matched_at)
                ? "component_tagger.changes.matched_untracked"
                : "component_tagger.changes.matched"
            }
            values={{ date: <FormattedDate value={result.matched_at} /> }}
          />{" "}
          <Button size="sm" onClick={() => onReview(result.stash_id)}>
            <FormattedMessage id="component_tagger.changes.review" />
          </Button>{" "}
          <Button
            size="sm"
            variant="secondary"
            onClick={dismiss}
            disabled={loading}
          >
            <FormattedMessage id="component_tagger.changes.dismiss" />
          </Button>
        </>
      )}
      {change === GQL.StashBoxSceneChange.Deleted && (
        <ExternalLink
          href={`${endpoint.replace(/graphql\/?$/, "")}scenes/${result.stash_id}`}
        >
          <FormattedMessage id="component_tagger.changes.open" />
        </ExternalLink>
      )}
    </div>
  );
};
