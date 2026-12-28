import React, { useMemo } from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import {
  mutateSceneStashBoxMatchReject,
  mutateSceneStashBoxMatchRestore,
} from "src/core/StashService";
import { useToast } from "src/hooks/Toast";
import { StashIDPill } from "src/components/Shared/StashID";
import { rejectionsByScene } from "./matchRejections";

// long enough to read it and press Undo
const undoDelay = 10000;

/** The rejected stash-box matches of the scenes on the page. */
export function useRejectedMatches(sceneIDs: string[], endpoint?: string) {
  const Toast = useToast();
  const { data, refetch } = GQL.useSceneRejectedMatchesQuery({
    variables: { ids: sceneIDs },
    skip: !endpoint || sceneIDs.length === 0,
    fetchPolicy: "network-only",
  });

  const rejected = useMemo(
    () => rejectionsByScene(data?.findScenes.scenes ?? []),
    [data]
  );

  async function restore(sceneID: string, stashID: string) {
    if (!endpoint) return false;
    try {
      await mutateSceneStashBoxMatchRestore({
        scene_id: sceneID,
        stash_box_endpoint: endpoint,
        stash_id: stashID,
      });
      return true;
    } catch (e) {
      Toast.error(e);
      return false;
    } finally {
      await refetch();
    }
  }

  async function reject(sceneID: string, stashID: string) {
    if (!endpoint) return;
    try {
      await mutateSceneStashBoxMatchReject({
        scene_id: sceneID,
        stash_box_endpoint: endpoint,
        stash_id: stashID,
      });
    } catch (e) {
      Toast.error(e);
      return;
    } finally {
      await refetch();
    }

    Toast.toast({
      delay: undoDelay,
      content: (
        <>
          <FormattedMessage id="toast.match_rejected" />{" "}
          <Button
            variant="link"
            className="p-0 align-baseline text-white"
            onClick={async () => {
              if (await restore(sceneID, stashID)) {
                Toast.success(<FormattedMessage id="toast.match_restored" />);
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

  return { rejected, reject, restore };
}

/** "1 rejected match hidden · Show" under the results of a scene. */
export const HiddenMatches: React.FC<{
  count: number;
  onShow: () => void;
}> = ({ count, onShow }) => {
  if (count === 0) return null;

  return (
    <div className="rejected-matches-hidden mt-2 text-muted">
      <FormattedMessage
        id="component_tagger.results.rejected_hidden"
        values={{ count }}
      />{" "}
      ·{" "}
      <Button variant="link" className="p-0 align-baseline" onClick={onShow}>
        <FormattedMessage id="actions.show" />
      </Button>
    </div>
  );
};

/** The rejected matches of a scene, each with a link and Restore. */
export const SceneRejectedMatches: React.FC<{ sceneID: string }> = ({
  sceneID,
}) => {
  const Toast = useToast();
  const { data, refetch } = GQL.useSceneRejectedMatchesQuery({
    variables: { ids: [sceneID] },
    fetchPolicy: "network-only",
  });
  const matches = data?.findScenes.scenes[0]?.rejected_stash_box_matches ?? [];

  async function restore(endpoint: string, stashID: string) {
    try {
      await mutateSceneStashBoxMatchRestore({
        scene_id: sceneID,
        stash_box_endpoint: endpoint,
        stash_id: stashID,
      });
    } catch (e) {
      Toast.error(e);
    } finally {
      refetch();
    }
  }

  if (matches.length === 0) return null;

  return (
    <div className="rejected-matches">
      <FormattedMessage id="component_tagger.results.rejected_matches" />
      <ul className="list-unstyled mb-0">
        {matches.map((m) => (
          <li key={`${m.endpoint} ${m.stash_id}`}>
            <StashIDPill stashID={m} linkType="scenes" />{" "}
            <Button
              variant="link"
              className="p-0 align-baseline"
              onClick={() => restore(m.endpoint, m.stash_id)}
            >
              <FormattedMessage id="actions.restore" />
            </Button>
          </li>
        ))}
      </ul>
    </div>
  );
};
