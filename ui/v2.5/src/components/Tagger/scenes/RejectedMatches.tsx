import React, { useContext, useMemo, useState } from "react";
import { Button, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import {
  mutateSceneStashBoxMatchReject,
  mutateSceneStashBoxMatchRestore,
} from "src/core/StashService";
import { useToast } from "src/hooks/Toast";
import { useConfigurationContext } from "src/hooks/Config";
import { StashIDPill } from "src/components/Shared/StashID";
import { ModalComponent } from "src/components/Shared/Modal";
import TextUtils from "src/utils/text";
import { IScrapedScene, TaggerStateContext } from "../context";
import {
  IReportFingerprint,
  rejectionsByScene,
  reportChoice,
  withReportChoice,
  wrongMatchAction,
  wrongMatchFingerprints,
} from "./matchRejections";

// long enough to read it and press Undo
const undoDelay = 10000;

/** The rejected stash-box matches of the scenes on the page. */
export function useRejectedMatches(sceneIDs: string[], endpoint?: string) {
  const Toast = useToast();
  const { config, setConfig } = useContext(TaggerStateContext);
  const boxName = useStashBoxName(endpoint);
  const [pending, setPending] = useState<IPendingReport>();
  const { data, refetch } = GQL.useSceneRejectedMatchesQuery({
    variables: { ids: sceneIDs },
    skip: !endpoint || sceneIDs.length === 0,
    fetchPolicy: "network-only",
  });

  const rejected = useMemo(
    () => rejectionsByScene(data?.findScenes.scenes ?? []),
    [data]
  );

  // scenes that are part of a file can't be reported
  const parts = useMemo(
    () =>
      new Set(
        (data?.findScenes.scenes ?? [])
          .filter((s) => s.start_time != null || s.end_time != null)
          .map((s) => s.id)
      ),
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

  async function reject(sceneID: string, stashID: string, report: boolean) {
    if (!endpoint) return;
    let result:
      | GQL.SceneStashBoxMatchRejectMutation["sceneStashBoxMatchReject"]
      | undefined;
    try {
      const { data: res } = await mutateSceneStashBoxMatchReject({
        scene_id: sceneID,
        stash_box_endpoint: endpoint,
        stash_id: stashID,
        report,
      });
      result = res?.sceneStashBoxMatchReject;
    } catch (e) {
      Toast.error(e);
      return;
    } finally {
      await refetch();
    }

    Toast.toast({
      delay: undoDelay,
      variant: result?.report_note ? "warning" : undefined,
      content: (
        <>
          <FormattedMessage id="toast.match_rejected" />{" "}
          {!!result?.reported_count && (
            <>
              <FormattedMessage
                id="toast.match_reported"
                values={{ count: result.reported_count, name: boxName }}
              />{" "}
            </>
          )}
          {result?.report_note && <>{result.report_note} </>}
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

  /**
   * "Wrong match": asks first whether to report it, unless the user chose to
   * remember an answer for this stash-box. Nothing is reported without that.
   */
  async function wrongMatch(
    scene: GQL.SlimSceneDataFragment,
    result: IScrapedScene
  ) {
    const stashID = result.remote_site_id;
    if (!endpoint || !stashID) return;
    const fingerprints = wrongMatchFingerprints(
      scene,
      result,
      parts.has(scene.id)
    );
    const action = wrongMatchAction(
      fingerprints.length,
      reportChoice(config.reportWrongMatches, endpoint)
    );
    if (action !== "ask") {
      await reject(scene.id, stashID, action === "report");
      return;
    }
    setPending({ sceneID: scene.id, stashID, fingerprints });
  }

  const reportDialog = pending && endpoint && (
    <ReportWrongMatchDialog
      name={boxName}
      fingerprints={pending.fingerprints}
      onCancel={() => setPending(undefined)}
      onConfirm={async (report, remember) => {
        setPending(undefined);
        if (remember) {
          setConfig({
            ...config,
            reportWrongMatches: withReportChoice(
              config.reportWrongMatches,
              endpoint,
              report ? "always" : "never"
            ),
          });
        }
        await reject(pending.sceneID, pending.stashID, report);
      }}
    />
  );

  return { rejected, reject, wrongMatch, restore, reportDialog };
}

interface IPendingReport {
  sceneID: string;
  stashID: string;
  fingerprints: IReportFingerprint[];
}

/** The name the user gave a stash-box, or its address. */
export function useStashBoxName(endpoint?: string) {
  const { configuration } = useConfigurationContext();
  const box = configuration.general.stashBoxes.find(
    (b) => b.endpoint === endpoint
  );
  return box?.name || endpoint || "";
}

/** Asks whether to report a wrong match, showing what would be sent. */
export const ReportWrongMatchDialog: React.FC<{
  name: string;
  fingerprints: IReportFingerprint[];
  onCancel: () => void;
  onConfirm: (report: boolean, remember: boolean) => void;
}> = ({ name, fingerprints, onCancel, onConfirm }) => {
  const intl = useIntl();
  // unticked: nothing is sent unless the user asks for it
  const [report, setReport] = useState(false);
  const [remember, setRemember] = useState(false);

  return (
    <ModalComponent
      show
      onHide={onCancel}
      header={intl.formatMessage({ id: "component_tagger.verb_wrong_match" })}
      accept={{
        text: intl.formatMessage({
          id: "component_tagger.report_dialog.accept",
        }),
        onClick: () => onConfirm(report, remember),
      }}
      cancel={{ onClick: onCancel, variant: "secondary" }}
    >
      <p>
        <FormattedMessage id="component_tagger.report_dialog.hidden" />
      </p>
      <Form.Check
        id="report-wrong-match"
        checked={report}
        onChange={(e) => setReport(e.currentTarget.checked)}
        label={
          <FormattedMessage
            id="component_tagger.report_dialog.report"
            values={{ name }}
          />
        }
      />
      <div className="report-wrong-match-details ml-4 mt-1 text-muted">
        <FormattedMessage
          id="component_tagger.report_dialog.sends"
          values={{ name, count: fingerprints.length }}
        />
        <ul className="mb-2">
          {fingerprints.map((fp) => (
            <li key={`${fp.algorithm} ${fp.hash}`}>
              {fp.algorithm} <code>{fp.hash}</code>,{" "}
              {TextUtils.secondsToTimestamp(fp.duration)}
            </li>
          ))}
        </ul>
      </div>
      <Form.Check
        id="report-wrong-match-remember"
        checked={remember}
        onChange={(e) => setRemember(e.currentTarget.checked)}
        label={
          <FormattedMessage id="component_tagger.report_dialog.remember" />
        }
      />
    </ModalComponent>
  );
};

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
            {m.reported && (
              <span className="text-muted">
                <FormattedMessage id="component_tagger.results.reported" />{" "}
              </span>
            )}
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
