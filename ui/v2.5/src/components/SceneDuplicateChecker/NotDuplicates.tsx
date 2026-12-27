import React, { useState } from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage } from "react-intl";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import {
  mutateSceneDuplicatesReject,
  mutateSceneDuplicatesRestore,
} from "src/core/StashService";
import { useToast } from "src/hooks/Toast";
import { objectTitle } from "src/core/files";
import { notDuplicateInputs } from "./rejectInputs";

// long enough to read it and press Undo
const undoDelay = 10000;

type Group = GQL.FindDuplicateScenesQuery["findDuplicateScenes"][number];

/** Marks the scenes of a group as not duplicates. */
export const NotDuplicatesButton: React.FC<{
  group: Group;
  isTicked: (id: string) => boolean;
  onChanged: () => void;
}> = ({ group, isTicked, onChanged }) => {
  const Toast = useToast();
  const [running, setRunning] = useState(false);
  const inputs = notDuplicateInputs(group, isTicked);

  async function change(
    mutate: (input: GQL.SceneDuplicatePairsInput) => Promise<unknown>,
    undo?: (input: GQL.SceneDuplicatePairsInput) => Promise<unknown>
  ) {
    const done: GQL.SceneDuplicatePairsInput[] = [];
    try {
      for (const input of inputs) {
        await mutate(input);
        done.push(input);
      }
      return true;
    } catch (e) {
      // each scene is its own request: take back the ones before, so that
      // nothing is left marked without an Undo
      if (undo) {
        for (const input of done) await undo(input).catch(() => {});
      }
      Toast.error(e);
      return false;
    } finally {
      onChanged();
    }
  }

  async function onClick() {
    setRunning(true);
    const done = await change(
      mutateSceneDuplicatesReject,
      mutateSceneDuplicatesRestore
    );
    setRunning(false);
    if (!done) return;

    Toast.toast({
      delay: undoDelay,
      content: (
        <>
          <FormattedMessage id="toast.not_duplicates" />{" "}
          <Button
            variant="link"
            className="p-0 align-baseline text-white"
            onClick={async () => {
              if (await change(mutateSceneDuplicatesRestore)) {
                Toast.success(
                  <FormattedMessage id="toast.not_duplicates_undone" />
                );
              }
            }}
          >
            <u>
              <FormattedMessage id="actions.undo" />
            </u>
          </Button>
        </>
      ),
    });
  }

  return (
    <Button
      className="edit-button"
      variant="secondary"
      data-action="not-duplicates"
      disabled={running || inputs.length === 0}
      onClick={onClick}
    >
      <FormattedMessage id="dupe_check.not_duplicates" />
    </Button>
  );
};

/** What a scene isn't a duplicate of, each with a button to take it back. */
export const NotDuplicateOf: React.FC<{
  sceneID: string;
  // the file names are shown for scenes without a title
  scenes: (Pick<GQL.Scene, "id" | "title"> & { files: { path: string }[] })[];
  onChanged: () => void;
}> = ({ sceneID, scenes, onChanged }) => {
  const Toast = useToast();

  async function restore(id: string) {
    try {
      await mutateSceneDuplicatesRestore({ scene_ids: [sceneID, id] });
    } catch (e) {
      Toast.error(e);
    } finally {
      onChanged();
    }
  }

  if (scenes.length === 0) return null;

  return (
    <div className="not-duplicate-of">
      <FormattedMessage id="dupe_check.not_duplicate_of" />
      <ul className="list-unstyled mb-0">
        {scenes.map((s) => (
          <li key={s.id}>
            <Link to={`/scenes/${s.id}`}>{objectTitle(s) || `#${s.id}`}</Link>{" "}
            <Button
              variant="link"
              className="p-0 align-baseline"
              onClick={() => restore(s.id)}
            >
              <FormattedMessage id="actions.restore" />
            </Button>
          </li>
        ))}
      </ul>
    </div>
  );
};

/** The same for the edit panel of a scene. */
export const SceneNotDuplicateOf: React.FC<{ sceneID: string }> = ({
  sceneID,
}) => {
  const { data, refetch } = GQL.useSceneNotDuplicateOfQuery({
    fetchPolicy: "no-cache",
    variables: { id: sceneID },
  });

  return (
    <NotDuplicateOf
      sceneID={sceneID}
      scenes={data?.findScene?.not_duplicate_of ?? []}
      onChanged={() => refetch()}
    />
  );
};
