import { sceneTimeToFileTime } from "src/utils/scenePlayback";
import { FavoriteIcon } from "src/components/Shared/FavoriteIcon";
import { Tab, Nav, Dropdown, Button } from "react-bootstrap";
import React, {
  useCallback,
  useEffect,
  useState,
  useMemo,
  useRef,
  useLayoutEffect,
} from "react";
import { FormattedMessage, useIntl } from "react-intl";
import { useHistory, RouteComponentProps } from "react-router-dom";
import { Helmet } from "react-helmet";
import * as GQL from "src/core/generated-graphql";
import {
  mutateMetadataScan,
  useFindScene,
  useSceneIncrementO,
  useSceneGenerateScreenshot,
  useSceneUpdate,
  useSceneUserDataUpdate,
  queryFindScenes,
  queryFindScenesByID,
  queryFindSceneMarkers,
  queryFindSceneMarkersByID,
} from "src/core/StashService";

import { SceneEditPanel } from "./SceneEditPanel";
import { ErrorMessage } from "src/components/Shared/ErrorMessage";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { Icon } from "src/components/Shared/Icon";
import { Counter } from "src/components/Shared/Counter";
import { useToast } from "src/hooks/Toast";
import SceneQueue, {
  QueuedItem,
  isCurrentQueuedItem,
  isQueuedMarker,
  queuedItemSceneID,
} from "src/models/sceneQueue";
import { ListFilterModel } from "src/models/list-filter/filter";
import Mousetrap from "mousetrap";
import { OrganizedButton } from "./OrganizedButton";
import { useCanAdminister, useCanModify } from "src/hooks/CurrentUser";
import { useConfigurationContext } from "src/hooks/Config";
import {
  getAbLoopPlugin,
  getPlayerPosition,
} from "src/components/ScenePlayer/util";
import {
  faEllipsisV,
  faChevronRight,
  faChevronLeft,
} from "@fortawesome/free-solid-svg-icons";
import { isPlayable, objectPath, objectTitle } from "src/core/files";
import { RatingSystem } from "src/components/Shared/Rating/RatingSystem";
import TextUtils from "src/utils/text";
import {
  OCounterButton,
  ViewCountButton,
} from "src/components/Shared/CountButton";
import { useRatingKeybinds } from "src/hooks/keybinds";
import { lazyComponent } from "src/utils/lazyComponent";
import cx from "classnames";
import { TruncatedText } from "src/components/Shared/TruncatedText";
import { PatchComponent, PatchContainerComponent } from "src/patch";
import { SceneMergeModal } from "../SceneMergeDialog";
import { goBackOrReplace } from "src/utils/history";
import { FormattedDate } from "src/components/Shared/Date";
import { StudioLogo } from "src/components/Shared/StudioLogo";
import { JobFragment, useMonitorJob } from "src/utils/job";
import { useSetWatchLater } from "../watchLater";
import { usePlayedFile } from "./playedFile";

const SubmitStashBoxDraft = lazyComponent(
  () => import("src/components/Dialogs/SubmitDraft")
);
const ScenePlayer = lazyComponent(
  () => import("src/components/ScenePlayer/ScenePlayer")
);

const GalleryViewer = lazyComponent(
  () => import("src/components/Galleries/GalleryViewer")
);
const ExternalPlayerButton = lazyComponent(
  () => import("./ExternalPlayerButton")
);

const QueueViewer = lazyComponent(() => import("./QueueViewer"));
const SceneMarkersPanel = lazyComponent(() => import("./SceneMarkersPanel"));
const SceneFileInfoPanel = lazyComponent(() => import("./SceneFileInfoPanel"));
const SceneDetailPanel = lazyComponent(() => import("./SceneDetailPanel"));
const SceneHistoryPanel = lazyComponent(() => import("./SceneHistoryPanel"));
const SceneGroupPanel = lazyComponent(() => import("./SceneGroupPanel"));
const SceneGalleriesPanel = lazyComponent(
  () => import("./SceneGalleriesPanel")
);
const DeleteScenesDialog = lazyComponent(() => import("../DeleteScenesDialog"));
const GenerateDialog = lazyComponent(
  () => import("../../Dialogs/GenerateDialog")
);
const SceneVideoFilterPanel = lazyComponent(
  () => import("./SceneVideoFilterPanel")
);

const VideoFrameRateResolution: React.FC<{
  width?: number;
  height?: number;
  frameRate?: number;
}> = ({ width, height, frameRate }) => {
  const intl = useIntl();

  const resolution = useMemo(() => {
    if (width && height) {
      const r = TextUtils.resolution(width, height);
      return (
        <span className="resolution" data-value={r}>
          {r}
        </span>
      );
    }
    return undefined;
  }, [width, height]);

  const frameRateDisplay = useMemo(() => {
    if (frameRate) {
      return (
        <span className="frame-rate" data-value={frameRate}>
          <FormattedMessage
            id="frames_per_second"
            values={{ value: intl.formatNumber(frameRate ?? 0) }}
          />
        </span>
      );
    }
    return undefined;
  }, [intl, frameRate]);

  const divider = useMemo(() => {
    return resolution && frameRateDisplay ? (
      <span className="divider"> | </span>
    ) : undefined;
  }, [resolution, frameRateDisplay]);

  return (
    <span>
      {frameRateDisplay}
      {divider}
      {resolution}
    </span>
  );
};

interface IProps {
  scene: GQL.SceneDataFragment;
  setTimestamp: (num: number) => void;
  queueScenes: QueuedItem[];
  onQueueNext: () => void;
  onQueuePrevious: () => void;
  onQueueRandom: () => void;
  onQueueSceneClicked: (item: QueuedItem) => void;
  onDelete: () => void;
  continuePlaylist: boolean;
  queueHasMoreScenes: boolean;
  onQueueMoreScenes: () => void;
  onQueueLessScenes: () => void;
  queueStart: number;
  collapsed: boolean;
  setCollapsed: (state: boolean) => void;
  setContinuePlaylist: (value: boolean) => void;
  loopQueue: boolean;
  setLoopQueue: (value: boolean) => void;
  loopScene: boolean;
  setLoopScene: (value: boolean) => void;
  initialTimestamp: number;
  onRefreshScene: () => Promise<void>;
  playedFileID?: string;
  onPlayFile?: (fileID: string) => void;
}

interface ISceneParams {
  id: string;
}

const ScenePageTabs = PatchContainerComponent<IProps>("ScenePage.Tabs");
const ScenePageTabContent = PatchContainerComponent<IProps>(
  "ScenePage.TabContent"
);

const ScenePage: React.FC<IProps> = PatchComponent("ScenePage", (props) => {
  const {
    scene,
    setTimestamp,
    queueScenes,
    onQueueNext,
    onQueuePrevious,
    onQueueRandom,
    onQueueSceneClicked,
    onDelete,
    continuePlaylist,
    queueHasMoreScenes,
    onQueueMoreScenes,
    onQueueLessScenes,
    queueStart,
    collapsed,
    setCollapsed,
    setContinuePlaylist,
    loopQueue,
    setLoopQueue,
    loopScene,
    setLoopScene,
    initialTimestamp,
    onRefreshScene,
  } = props;

  const Toast = useToast();
  const intl = useIntl();
  const history = useHistory();
  const [updateScene] = useSceneUpdate();
  const [setSceneUserData] = useSceneUserDataUpdate();
  const setWatchLater = useSetWatchLater();
  const [generateScreenshot] = useSceneGenerateScreenshot();
  const [screenshotJobID, setScreenshotJobID] = useState<string>();
  const { configuration } = useConfigurationContext();
  const { showStudioText } = configuration?.ui ?? {};

  const [showDraftModal, setShowDraftModal] = useState(false);
  const boxes = configuration?.general?.stashBoxes ?? [];

  const [incrementO] = useSceneIncrementO(scene.id);

  const [organizedLoading, setOrganizedLoading] = useState(false);

  const canModify = useCanModify();
  const canAdminister = useCanAdminister();
  const [activeTabKey, setActiveTabKey] = useState("scene-details-panel");

  const [isMerging, setIsMerging] = useState(false);
  const [isDeleteAlertOpen, setIsDeleteAlertOpen] = useState<boolean>(false);
  const [isGenerateDialogOpen, setIsGenerateDialogOpen] = useState(false);

  const onScreenshotJobComplete = useCallback(
    async (job?: JobFragment) => {
      setScreenshotJobID(undefined);

      if (job?.status === GQL.JobStatus.Failed) {
        Toast.error(job.error);
        return;
      }

      if (job?.status === GQL.JobStatus.Cancelled) {
        return;
      }

      await onRefreshScene();
      Toast.success(intl.formatMessage({ id: "toast.screenshot_generated" }));
    },
    [Toast, intl, onRefreshScene]
  );

  useMonitorJob(screenshotJobID, onScreenshotJobComplete);

  const onIncrementOClick = async () => {
    try {
      await incrementO();
    } catch (e) {
      Toast.error(e);
    }
  };

  function setRating(v: number | null) {
    setSceneUserData({
      variables: {
        input: {
          id: scene.id,
          rating100: v,
        },
      },
    });
  }

  useRatingKeybinds(
    true,
    configuration?.ui.ratingSystemOptions?.type,
    setRating
  );

  // set up hotkeys
  useEffect(() => {
    Mousetrap.bind("a", () => setActiveTabKey("scene-details-panel"));
    Mousetrap.bind("q", () => setActiveTabKey("scene-queue-panel"));
    if (canModify) {
      Mousetrap.bind("e", () => setActiveTabKey("scene-edit-panel"));
      Mousetrap.bind("d d", () => setIsDeleteAlertOpen(true));
    }
    Mousetrap.bind("k", () => setActiveTabKey("scene-markers-panel"));
    Mousetrap.bind("i", () => setActiveTabKey("scene-file-info-panel"));
    Mousetrap.bind("h", () => setActiveTabKey("scene-history-panel"));
    Mousetrap.bind("o", () => {
      onIncrementOClick();
    });
    Mousetrap.bind("p n", () => onQueueNext());
    Mousetrap.bind("p p", () => onQueuePrevious());
    Mousetrap.bind("p r", () => onQueueRandom());
    Mousetrap.bind(",", () => setCollapsed(!collapsed));
    if (canAdminister) {
      Mousetrap.bind("c c", () => {
        onGenerateScreenshot(getPlayerPosition());
      });
      Mousetrap.bind("c d", () => {
        onGenerateScreenshot();
      });
    }

    return () => {
      Mousetrap.unbind("a");
      Mousetrap.unbind("q");
      Mousetrap.unbind("e");
      Mousetrap.unbind("k");
      Mousetrap.unbind("i");
      Mousetrap.unbind("h");
      Mousetrap.unbind("o");
      Mousetrap.unbind("d d");
      Mousetrap.unbind("p n");
      Mousetrap.unbind("p p");
      Mousetrap.unbind("p r");
      Mousetrap.unbind(",");
      Mousetrap.unbind("c c");
      Mousetrap.unbind("c d");
    };
  });

  async function onSave(input: GQL.SceneCreateInput) {
    await updateScene({
      variables: {
        input: {
          id: scene.id,
          ...input,
        },
      },
    });
    Toast.success(
      intl.formatMessage(
        { id: "toast.updated_entity" },
        { entity: intl.formatMessage({ id: "scene" }).toLocaleLowerCase() }
      )
    );
  }

  const onOrganizedClick = async () => {
    try {
      setOrganizedLoading(true);
      await updateScene({
        variables: {
          input: {
            id: scene.id,
            organized: !scene.organized,
          },
        },
      });
    } catch (e) {
      Toast.error(e);
    } finally {
      setOrganizedLoading(false);
    }
  };

  function onClickMarker(marker: GQL.SceneMarkerDataFragment) {
    const abLoopPlugin = getAbLoopPlugin();
    const opts = abLoopPlugin?.getOptions();
    const start = opts?.start;
    const end = opts?.end;

    const hasLoopRange =
      opts?.enabled &&
      typeof start === "number" &&
      typeof end === "number" &&
      Number.isFinite(start) &&
      Number.isFinite(end);

    if (
      abLoopPlugin &&
      opts &&
      hasLoopRange &&
      (marker.seconds < Math.min(start as number, end as number) ||
        marker.seconds > Math.max(start as number, end as number))
    ) {
      abLoopPlugin.setOptions({
        ...opts,
        enabled: false,
      });
    }

    setTimestamp(marker.seconds);
  }

  function onLoopMarker(marker: GQL.SceneMarkerDataFragment) {
    if (marker.end_seconds == null) return;

    setTimestamp(marker.seconds);
    const start = Math.min(marker.seconds, marker.end_seconds);
    const end = Math.max(marker.seconds, marker.end_seconds);
    const abLoopPlugin = getAbLoopPlugin();
    const opts = abLoopPlugin?.getOptions();

    if (opts && abLoopPlugin) {
      abLoopPlugin.setOptions({
        ...opts,
        start,
        end,
        enabled: true,
      });
    }
  }

  async function onRescan() {
    await mutateMetadataScan({
      paths: [objectPath(scene)],
      rescan: true,
    });

    Toast.success(
      intl.formatMessage(
        { id: "toast.rescanning_entity" },
        {
          count: 1,
          singularEntity: intl
            .formatMessage({ id: "scene" })
            .toLocaleLowerCase(),
        }
      )
    );
  }

  async function onGenerateScreenshot(at?: number) {
    try {
      const result = await generateScreenshot({
        variables: {
          id: scene.id,
          at: at === undefined ? undefined : sceneTimeToFileTime(scene, at),
        },
      });
      const jobID = result.data?.sceneGenerateScreenshot;
      if (jobID) {
        setScreenshotJobID(jobID);
      }
      Toast.success(intl.formatMessage({ id: "toast.generating_screenshot" }));
    } catch (e) {
      Toast.error(e);
    }
  }

  function onDeleteDialogClosed(deleted: boolean) {
    setIsDeleteAlertOpen(false);
    if (deleted) {
      onDelete();
    }
  }

  function maybeRenderMergeDialog() {
    if (!scene.id || !isMerging) return;
    return (
      <SceneMergeModal
        show
        onClose={(mergedId) => {
          setIsMerging(false);
          if (mergedId !== undefined && mergedId !== scene.id) {
            // By default, the merge destination is the current scene, but
            // the user can change it, in which case we need to redirect.
            history.replace(`/scenes/${mergedId}`);
          }
        }}
        scenes={[{ id: scene.id, title: objectTitle(scene) }]}
      />
    );
  }

  function maybeRenderDeleteDialog() {
    if (isDeleteAlertOpen) {
      return (
        <DeleteScenesDialog selected={[scene]} onClose={onDeleteDialogClosed} />
      );
    }
  }

  function maybeRenderSceneGenerateDialog() {
    if (isGenerateDialogOpen) {
      return (
        <GenerateDialog
          selectedIds={[scene.id]}
          onClose={() => {
            setIsGenerateDialogOpen(false);
          }}
          type="scene"
        />
      );
    }
  }

  const renderOperations = () => (
    <Dropdown>
      <Dropdown.Toggle
        variant="secondary"
        id="operation-menu"
        className="minimal"
        title={intl.formatMessage({ id: "operations" })}
      >
        <Icon icon={faEllipsisV} />
      </Dropdown.Toggle>
      <Dropdown.Menu className="bg-secondary text-white">
        <Dropdown.Item
          key="watch-later"
          className="bg-secondary text-white"
          onClick={() => setWatchLater([scene.id], !scene.watch_later_at)}
        >
          <FormattedMessage
            id={
              scene.watch_later_at
                ? "actions.remove_watch_later"
                : "actions.watch_later"
            }
          />
        </Dropdown.Item>
        {canModify && (
          <Dropdown.Item
            key="make-group"
            className="bg-secondary text-white"
            onClick={() =>
              history.push(`/groups/new?from_scene_id=${scene.id}`)
            }
          >
            <FormattedMessage id="actions.make_group_from_scene" />
          </Dropdown.Item>
        )}
        {canAdminister && !!scene.files.length && (
          <Dropdown.Item
            key="rescan"
            className="bg-secondary text-white"
            onClick={() => onRescan()}
          >
            <FormattedMessage id="actions.rescan" />
          </Dropdown.Item>
        )}
        {canAdminister && (
          <Dropdown.Item
            key="generate"
            className="bg-secondary text-white"
            onClick={() => setIsGenerateDialogOpen(true)}
          >
            <FormattedMessage id="actions.generate" />…
          </Dropdown.Item>
        )}
        {canModify && boxes.length > 0 && (
          <Dropdown.Item
            key="submit"
            className="bg-secondary text-white"
            onClick={() => setShowDraftModal(true)}
          >
            <FormattedMessage id="actions.submit_stash_box" />
          </Dropdown.Item>
        )}
        {canModify && (
          <Dropdown.Item
            key="merge-scene"
            className="bg-secondary text-white"
            onClick={() => setIsMerging(true)}
          >
            <FormattedMessage id="actions.merge" />
            ...
          </Dropdown.Item>
        )}
        {canModify && (
          <Dropdown.Item
            key="delete-scene"
            className="bg-secondary text-white"
            onClick={() => setIsDeleteAlertOpen(true)}
          >
            <FormattedMessage
              id="actions.delete"
              values={{ entityType: intl.formatMessage({ id: "scene" }) }}
            />
          </Dropdown.Item>
        )}
      </Dropdown.Menu>
    </Dropdown>
  );

  const renderTabs = () => (
    <Tab.Container
      activeKey={activeTabKey}
      onSelect={(k) => k && setActiveTabKey(k)}
    >
      <div>
        <Nav variant="tabs" className="mr-auto">
          <ScenePageTabs {...props}>
            <Nav.Item>
              <Nav.Link eventKey="scene-details-panel">
                <FormattedMessage id="details" />
              </Nav.Link>
            </Nav.Item>
            {queueScenes.length > 0 ? (
              <Nav.Item>
                <Nav.Link eventKey="scene-queue-panel">
                  <FormattedMessage id="queue" />
                </Nav.Link>
              </Nav.Item>
            ) : (
              ""
            )}
            <Nav.Item>
              <Nav.Link eventKey="scene-markers-panel">
                <FormattedMessage id="markers" />
              </Nav.Link>
            </Nav.Item>
            {scene.groups.length > 0 ? (
              <Nav.Item>
                <Nav.Link eventKey="scene-group-panel">
                  <FormattedMessage
                    id="countables.groups"
                    values={{ count: scene.groups.length }}
                  />
                </Nav.Link>
              </Nav.Item>
            ) : (
              ""
            )}
            {scene.galleries.length >= 1 ? (
              <Nav.Item>
                <Nav.Link eventKey="scene-galleries-panel">
                  <FormattedMessage
                    id="countables.galleries"
                    values={{ count: scene.galleries.length }}
                  />
                </Nav.Link>
              </Nav.Item>
            ) : undefined}
            <Nav.Item>
              <Nav.Link eventKey="scene-video-filter-panel">
                <FormattedMessage id="effect_filters.name" />
              </Nav.Link>
            </Nav.Item>
            <Nav.Item>
              <Nav.Link eventKey="scene-file-info-panel">
                <FormattedMessage id="file_info" />
                <Counter count={scene.files.length} hideZero hideOne />
              </Nav.Link>
            </Nav.Item>
            <Nav.Item>
              <Nav.Link eventKey="scene-history-panel">
                <FormattedMessage id="history" />
              </Nav.Link>
            </Nav.Item>
            {canModify && (
              <Nav.Item>
                <Nav.Link eventKey="scene-edit-panel">
                  <FormattedMessage id="actions.edit" />
                </Nav.Link>
              </Nav.Item>
            )}
          </ScenePageTabs>
        </Nav>
      </div>

      <Tab.Content>
        <ScenePageTabContent {...props}>
          <Tab.Pane eventKey="scene-details-panel">
            <SceneDetailPanel scene={scene} />
          </Tab.Pane>
          <Tab.Pane eventKey="scene-queue-panel">
            <QueueViewer
              scenes={queueScenes}
              currentID={scene.id}
              currentMarkerSeconds={initialTimestamp}
              continue={continuePlaylist}
              setContinue={setContinuePlaylist}
              onSceneClicked={onQueueSceneClicked}
              onNext={onQueueNext}
              onPrevious={onQueuePrevious}
              onRandom={onQueueRandom}
              start={queueStart}
              hasMoreScenes={queueHasMoreScenes}
              onLessScenes={onQueueLessScenes}
              onMoreScenes={onQueueMoreScenes}
              loopQueue={loopQueue}
              setLoopQueue={setLoopQueue}
              loopScene={loopScene}
              setLoopScene={setLoopScene}
            />
          </Tab.Pane>
          <Tab.Pane eventKey="scene-markers-panel">
            <SceneMarkersPanel
              sceneId={scene.id}
              scenePerformers={scene.performers}
              onClickMarker={onClickMarker}
              onLoopMarker={onLoopMarker}
              isVisible={activeTabKey === "scene-markers-panel"}
            />
          </Tab.Pane>
          <Tab.Pane eventKey="scene-group-panel">
            <SceneGroupPanel scene={scene} />
          </Tab.Pane>
          {scene.galleries.length >= 1 && (
            <Tab.Pane eventKey="scene-galleries-panel">
              <SceneGalleriesPanel galleries={scene.galleries} />
              {scene.galleries.length === 1 && (
                <GalleryViewer galleryId={scene.galleries[0].id} />
              )}
            </Tab.Pane>
          )}
          <Tab.Pane eventKey="scene-video-filter-panel">
            <SceneVideoFilterPanel scene={scene} />
          </Tab.Pane>
          <Tab.Pane
            className="file-info-panel"
            eventKey="scene-file-info-panel"
          >
            <SceneFileInfoPanel
              scene={scene}
              playedFileID={props.playedFileID}
              onPlayFile={props.onPlayFile}
            />
          </Tab.Pane>
          {canModify && (
            <Tab.Pane eventKey="scene-edit-panel" mountOnEnter>
              {/* Changing scenes discards the previous scene's local edit state. */}
              <SceneEditPanel
                key={scene.id}
                isVisible={activeTabKey === "scene-edit-panel"}
                scene={scene}
                onGenerateThumbFromCurrent={() =>
                  onGenerateScreenshot(getPlayerPosition())
                }
                onGenerateThumbDefault={() => onGenerateScreenshot()}
                onSubmit={onSave}
                onDelete={() => setIsDeleteAlertOpen(true)}
              />
            </Tab.Pane>
          )}
          <Tab.Pane eventKey="scene-history-panel">
            <SceneHistoryPanel scene={scene} />
          </Tab.Pane>
        </ScenePageTabContent>
      </Tab.Content>
    </Tab.Container>
  );

  function getCollapseButtonIcon() {
    return collapsed ? faChevronRight : faChevronLeft;
  }

  const title = objectTitle(scene);

  const file = useMemo(
    () => (scene.files.length > 0 ? scene.files[0] : undefined),
    [scene]
  );

  return (
    <>
      <Helmet>
        <title>{title}</title>
      </Helmet>
      {maybeRenderSceneGenerateDialog()}
      {maybeRenderMergeDialog()}
      {maybeRenderDeleteDialog()}
      <div
        className={`scene-tabs order-xl-first order-last ${
          collapsed ? "collapsed" : ""
        }`}
      >
        <div>
          <div className="scene-header-container">
            <StudioLogo studio={scene.studio} showText={showStudioText} />
            <h3 className={cx("scene-header", { "no-studio": !scene.studio })}>
              <TruncatedText lineCount={2} text={title} />
            </h3>
          </div>

          <div className="scene-subheader">
            <span className="date" data-value={scene.date}>
              {!!scene.date && <FormattedDate value={scene.date} />}
            </span>
            <VideoFrameRateResolution
              width={file?.width}
              height={file?.height}
              frameRate={file?.frame_rate}
            />
          </div>

          <div className="scene-toolbar">
            <span className="scene-toolbar-group">
              <FavoriteIcon
                favorite={scene.favorite}
                onToggleFavorite={(favorite) => {
                  setSceneUserData({
                    variables: { input: { id: scene.id, favorite } },
                  }).catch(Toast.error);
                }}
              />
              <RatingSystem
                value={scene.rating100}
                onSetRating={setRating}
                clickToRate
                withoutContext
              />
            </span>
            <span className="scene-toolbar-group">
              <span>
                <ExternalPlayerButton scene={scene} />
              </span>
              <span>
                {/* plays are counted by playing, not by tapping (#1970);
                    the button opens the history, where one can be added */}
                <ViewCountButton
                  value={scene.play_count ?? 0}
                  onValueClicked={() => setActiveTabKey("scene-history-panel")}
                />
              </span>
              <span>
                <OCounterButton
                  value={scene.o_counter ?? 0}
                  onIncrement={() => onIncrementOClick()}
                />
              </span>
              <span>
                <OrganizedButton
                  loading={organizedLoading}
                  organized={scene.organized}
                  onClick={onOrganizedClick}
                />
              </span>
              <span>{renderOperations()}</span>
            </span>
          </div>
        </div>
        {renderTabs()}
      </div>
      <div className="scene-divider d-none d-xl-block">
        <Button onClick={() => setCollapsed(!collapsed)}>
          <Icon className="fa-fw" icon={getCollapseButtonIcon()} />
        </Button>
      </div>
      <SubmitStashBoxDraft
        type="scene"
        boxes={boxes}
        entity={scene}
        show={showDraftModal}
        onHide={() => setShowDraftModal(false)}
      />
    </>
  );
});

// fetch a page of a filtered queue, which holds either scenes or markers
async function queryQueuePage(
  filter: ListFilterModel
): Promise<{ items: QueuedItem[]; count: number }> {
  if (filter.mode === GQL.FilterMode.SceneMarkers) {
    const query = await queryFindSceneMarkers(filter);
    const { scene_markers, count } = query.data.findSceneMarkers;
    return { items: scene_markers, count };
  }

  const query = await queryFindScenes(filter);
  const { scenes, count } = query.data.findScenes;
  return { items: scenes, count };
}

// the scene a queued item plays must have a file
function isQueuedItemPlayable(item: QueuedItem) {
  return isPlayable(isQueuedMarker(item) ? item.scene : item);
}

const SceneLoader: React.FC<RouteComponentProps<ISceneParams>> = ({
  location,
  history,
  match,
}) => {
  const { id } = match.params;
  const { configuration } = useConfigurationContext();
  const { data, loading, error, refetch } = useFindScene(id);

  const [scene, setScene] = useState<GQL.SceneDataFragment>();
  const {
    playerScene,
    playedFileID,
    playFile,
    startTime: fileStartTime,
  } = usePlayedFile(scene);

  const onRefreshScene = useCallback(async () => {
    const result = await refetch();
    if (result.data?.findScene) {
      setScene(result.data.findScene);
    }
  }, [refetch]);

  // useLayoutEffect to update before paint
  useLayoutEffect(() => {
    // only update scene when loading is done
    if (!loading) {
      setScene(data?.findScene ?? undefined);
    }
  }, [data, loading]);

  const queryParams = useMemo(
    () => new URLSearchParams(location.search),
    [location.search]
  );
  const sceneQueue = useMemo(
    () => SceneQueue.fromQueryParameters(queryParams),
    [queryParams]
  );
  const queryContinue = useMemo(() => {
    const cont = queryParams.get("continue");
    if (cont) {
      return cont === "true";
    } else {
      return !!configuration?.interface.continuePlaylistDefault;
    }
  }, [configuration?.interface.continuePlaylistDefault, queryParams]);

  const queryLoop = useMemo(() => {
    const loop = queryParams.get("loop");
    if (loop) {
      return loop === "true";
    }
    return !!configuration?.interface.loopPlaylistDefault;
  }, [configuration?.interface.loopPlaylistDefault, queryParams]);

  const [queueScenes, setQueueScenes] = useState<QueuedItem[]>([]);

  const [collapsed, setCollapsed] = useState(false);
  const [continuePlaylist, setContinuePlaylist] = useState(queryContinue);
  const [hideScrubber, setHideScrubber] = useState(
    !(configuration?.interface.showScrubber ?? true)
  );

  const _setTimestamp = useRef<(value: number) => void>();
  // t is either a start time, or a start and end time separated by a comma
  // (used when playing a marker)
  const [initialTimestamp, initialEndstamp] = useMemo(() => {
    const [start, end] = (queryParams.get("t") ?? "").split(",");

    // 0 is a time as well, so it isn't the same as none
    const s = start ? Number(start) : Number.NaN;
    const e = end ? Number(end) : Number.NaN;
    return [
      Number.isNaN(s) ? undefined : s,
      Number.isNaN(e) ? null : e,
    ] as const;
  }, [queryParams]);

  const [queueTotal, setQueueTotal] = useState(0);
  const [queueStart, setQueueStart] = useState(1);

  const autoplay = queryParams.get("autoplay") === "true";
  const autoPlayOnSelected =
    configuration?.interface.autostartVideoOnPlaySelected ?? false;

  const playNextOnDelete = configuration?.ui.playNextOnDelete ?? false;

  const currentQueueIndex = useMemo(
    () =>
      queueScenes.findIndex((s) =>
        isCurrentQueuedItem(s, id, initialTimestamp ?? 0)
      ),
    [queueScenes, id, initialTimestamp]
  );

  // starts from the loop URL parameter, or the loop playlist default setting
  const [loopQueue, setLoopQueue] = useState(queryLoop);
  const [loopScene, setLoopScene] = useState(false);

  const forceLoop =
    (continuePlaylist && loopScene) ||
    (continuePlaylist && loopQueue && queueTotal === 1);

  function getSetTimestamp(fn: (value: number) => void) {
    _setTimestamp.current = fn;
  }

  function setTimestamp(value: number) {
    if (_setTimestamp.current) {
      _setTimestamp.current(value);
    }
  }

  // set up hotkeys
  useEffect(() => {
    Mousetrap.bind(".", () => setHideScrubber((value) => !value));

    return () => {
      Mousetrap.unbind(".");
    };
  }, []);

  useEffect(() => {
    async function getQueueFilterScenes(filter: ListFilterModel) {
      const { items, count } = await queryQueuePage(filter);
      setQueueScenes(items);
      setQueueTotal(count);
      setQueueStart((filter.currentPage - 1) * filter.itemsPerPage + 1);
    }

    async function getQueueScenes(sceneIDs: number[]) {
      const query = await queryFindScenesByID(sceneIDs);
      const { scenes, count } = query.data.findScenes;
      setQueueScenes(scenes);
      setQueueTotal(count);
      setQueueStart(1);
    }

    async function getQueueSceneMarkers(sceneMarkerIDs: number[]) {
      const query = await queryFindSceneMarkersByID(sceneMarkerIDs);
      const { scene_markers, count } = query.data.findSceneMarkers;
      setQueueScenes(scene_markers);
      setQueueTotal(count);
      setQueueStart(1);
    }

    if (sceneQueue.query) {
      getQueueFilterScenes(sceneQueue.query);
    } else if (sceneQueue.sceneIDs) {
      getQueueScenes(sceneQueue.sceneIDs);
    } else if (sceneQueue.sceneMarkerIDs) {
      getQueueSceneMarkers(sceneQueue.sceneMarkerIDs);
    }
  }, [sceneQueue]);

  async function onQueueLessScenes() {
    if (!sceneQueue.query || queueStart <= 1) {
      return;
    }

    const filterCopy = sceneQueue.query.clone();
    const newStart = queueStart - filterCopy.itemsPerPage;
    filterCopy.currentPage = Math.ceil(newStart / filterCopy.itemsPerPage);
    const { items: scenes } = await queryQueuePage(filterCopy);

    // prepend scenes to scene list
    const newScenes = scenes.concat(queueScenes);
    setQueueScenes(newScenes);
    setQueueStart(newStart);

    return scenes;
  }

  const queueHasMoreScenes = useMemo(() => {
    return queueStart + queueScenes.length - 1 < queueTotal;
  }, [queueStart, queueScenes, queueTotal]);

  async function onQueueMoreScenes() {
    if (!sceneQueue.query || !queueHasMoreScenes) {
      return;
    }

    const filterCopy = sceneQueue.query.clone();
    const newStart = queueStart + queueScenes.length;
    filterCopy.currentPage = Math.ceil(newStart / filterCopy.itemsPerPage);
    const { items: scenes } = await queryQueuePage(filterCopy);

    // append scenes to scene list
    const newScenes = queueScenes.concat(scenes);
    setQueueScenes(newScenes);
    // don't change queue start
    return scenes;
  }

  async function onQueueFirstScenes() {
    if (!sceneQueue.query || queueStart <= 1) {
      return;
    }

    // replace the loaded scenes with the first page
    const filterCopy = sceneQueue.query.clone();
    filterCopy.currentPage = 1;
    const { items } = await queryQueuePage(filterCopy);
    setQueueScenes(items);
    setQueueStart(1);

    return items;
  }

  async function onQueueLastScenes() {
    if (!sceneQueue.query || !queueHasMoreScenes) {
      return;
    }

    // replace the loaded scenes with the last page
    const filterCopy = sceneQueue.query.clone();
    filterCopy.currentPage = Math.ceil(queueTotal / filterCopy.itemsPerPage);
    const { items } = await queryQueuePage(filterCopy);
    setQueueScenes(items);
    setQueueStart((filterCopy.currentPage - 1) * filterCopy.itemsPerPage + 1);

    return items;
  }

  function loadQueueItem(
    item: QueuedItem,
    autoPlay?: boolean,
    newPage?: number,
    queue: SceneQueue = sceneQueue
  ) {
    if (isQueuedMarker(item)) {
      const sceneLink = queue.makeLink(item.scene.id, {
        newPage,
        autoPlay,
        continue: continuePlaylist,
        loop: loopQueue,
        start: item.seconds,
        end: item.end_seconds,
      });
      history.replace(sceneLink);

      // the scene page does not reload if the scene is the same, so move
      // the player to the marker
      if (item.scene.id === id) {
        setTimestamp(item.seconds);
      }
      return;
    }

    const sceneLink = queue.makeLink(item.id, {
      newPage,
      autoPlay,
      continue: continuePlaylist,
      loop: loopQueue,
    });
    history.replace(sceneLink);
  }

  // skipUnplayable steps over scenes that have no file. Set it when advancing
  // without the user choosing the destination, since a scene that can't be
  // played never finishes and so would stall the queue.
  // loop wraps around to the start of the queue after the last scene; it is on
  // unless false is passed.
  // Returns true if a next scene was loaded. queue may be provided to navigate
  // using a queue other than the current one, and skipSceneID skips items of
  // that scene.
  async function queueNext(
    autoPlay: boolean,
    skipUnplayable = false,
    loop?: boolean,
    queue?: SceneQueue,
    skipSceneID?: string
  ) {
    if (currentQueueIndex === -1) return false;

    const canLoad = (s: QueuedItem) =>
      (!skipUnplayable || isQueuedItemPlayable(s)) &&
      (!skipSceneID || queuedItemSceneID(s) !== skipSceneID);

    const next = queueScenes.slice(currentQueueIndex + 1).find(canLoad);
    if (next) {
      loadQueueItem(next, autoPlay, undefined, queue);
      return true;
    }

    if (queueHasMoreScenes) {
      // if we're at the end of the queue, load more scenes
      const loadedScenes = await onQueueMoreScenes();
      const target = loadedScenes?.find(canLoad);
      if (target) {
        // set the page to the next page
        const newPage = (sceneQueue.query?.currentPage ?? 0) + 1;
        loadQueueItem(target, autoPlay, newPage, queue);
        return true;
      }
    } else if (loop !== false) {
      // no more scenes in queue
      if (queueStart > 1) {
        // load the first page and jump to the first scene
        const loadedScenes = await onQueueFirstScenes();
        const target = loadedScenes?.find(canLoad);
        if (target) {
          loadQueueItem(target, autoPlay, 1);
          return true;
        }
      } else {
        // jump to first scene in queue
        const target = queueScenes.find(canLoad);
        if (target) {
          loadQueueItem(target, autoPlay);
          return true;
        }
      }
    }

    return false;
  }

  async function queuePrevious(autoPlay: boolean) {
    if (currentQueueIndex === -1) return;

    if (currentQueueIndex > 0) {
      loadQueueItem(queueScenes[currentQueueIndex - 1], autoPlay);
    } else {
      // if we're at the beginning of the queue, load the previous page
      if (queueStart > 1) {
        const loadedScenes = await onQueueLessScenes();
        if (loadedScenes && loadedScenes.length > 0) {
          const newPage = (sceneQueue.query?.currentPage ?? 0) - 1;
          loadQueueItem(
            loadedScenes[loadedScenes.length - 1],
            autoPlay,
            newPage
          );
        }
      } else if (queueHasMoreScenes) {
        // we're at the first scene of the first page and the queue has more
        // pages. Jump to the last scene in the last page.
        const loadedScenes = await onQueueLastScenes();
        if (loadedScenes && loadedScenes.length > 0) {
          const newPage = Math.ceil(
            queueTotal / (sceneQueue.query?.itemsPerPage ?? 1)
          );
          loadQueueItem(
            loadedScenes[loadedScenes.length - 1],
            autoPlay,
            newPage
          );
        }
      } else {
        // we're at the beginning of the queue and there are no more pages,
        // so jump to the last scene in the queue.
        loadQueueItem(queueScenes[queueScenes.length - 1], autoPlay);
      }
    }
  }

  async function queueRandom(autoPlay: boolean) {
    if (sceneQueue.query) {
      const { query } = sceneQueue;
      const pages = Math.ceil(queueTotal / query.itemsPerPage);
      const page = Math.floor(Math.random() * pages) + 1;
      const index = Math.floor(
        Math.random() * Math.min(query.itemsPerPage, queueTotal)
      );
      const filterCopy = sceneQueue.query.clone();
      filterCopy.currentPage = page;
      const { items } = await queryQueuePage(filterCopy);
      if (items.length > index) {
        // navigate to the scene player page
        loadQueueItem(items[index], autoPlay, page);
      }
    } else if (queueTotal !== 0) {
      const index = Math.floor(Math.random() * queueTotal);
      loadQueueItem(queueScenes[index], autoPlay);
    }
  }

  function onComplete() {
    // looping a marker: go back to its start instead of moving on
    const current = queueScenes[currentQueueIndex];
    if (continuePlaylist && loopScene && current && isQueuedMarker(current)) {
      setTimestamp(current.seconds);
      return;
    }

    // load the next scene if we're continuing
    if (continuePlaylist) {
      queueNext(true, true, loopQueue);
    }
  }

  async function onDelete() {
    // the scene no longer exists, so drop it (and, in a marker queue, its
    // other markers) from the queue. Otherwise the queue viewer and the
    // previous/next buttons will navigate to a scene that can't be loaded.
    const remainingQueue = sceneQueue.withoutSceneID(id);
    const removed = Math.max(
      queueScenes.filter((s) => queuedItemSceneID(s) === id).length,
      1
    );
    setQueueScenes((scenes) =>
      scenes.filter((s) => queuedItemSceneID(s) !== id)
    );
    setQueueTotal((total) => Math.max(total - removed, 0));

    // move to the next scene in the queue if configured to do so, or if
    // we're continuing the playlist
    if (continuePlaylist || playNextOnDelete) {
      // don't wrap around to the start after deleting the last scene, and
      // skip other markers of the deleted scene
      if (
        await queueNext(autoPlayOnSelected, false, false, remainingQueue, id)
      ) {
        return;
      }
    }

    goBackOrReplace(history, "/scenes");
  }

  function getScenePage(item: QueuedItem) {
    if (!sceneQueue.query) return;

    // find the page that the item is on
    const index = queueScenes.indexOf(item);

    if (index === -1) return;

    const perPage = sceneQueue.query.itemsPerPage;
    return Math.floor((index + queueStart - 1) / perPage) + 1;
  }

  function onQueueSceneClicked(item: QueuedItem) {
    loadQueueItem(item, autoPlayOnSelected, getScenePage(item));
  }

  if (!scene) {
    if (loading) return <LoadingIndicator />;
    if (error) return <ErrorMessage error={error.message} />;
    return <ErrorMessage error={`No scene found with id ${id}.`} />;
  }

  return (
    <div className="row">
      <ScenePage
        scene={scene}
        setTimestamp={setTimestamp}
        queueScenes={queueScenes}
        queueStart={queueStart}
        onDelete={onDelete}
        onQueueNext={() => queueNext(autoPlayOnSelected)}
        onQueuePrevious={() => queuePrevious(autoPlayOnSelected)}
        onQueueRandom={() => queueRandom(autoPlayOnSelected)}
        onQueueSceneClicked={onQueueSceneClicked}
        continuePlaylist={continuePlaylist}
        queueHasMoreScenes={queueHasMoreScenes}
        onQueueLessScenes={onQueueLessScenes}
        onQueueMoreScenes={onQueueMoreScenes}
        collapsed={collapsed}
        setCollapsed={setCollapsed}
        setContinuePlaylist={setContinuePlaylist}
        loopQueue={loopQueue}
        setLoopQueue={setLoopQueue}
        loopScene={loopScene}
        setLoopScene={setLoopScene}
        initialTimestamp={initialTimestamp ?? 0}
        onRefreshScene={onRefreshScene}
        playedFileID={playedFileID}
        onPlayFile={playFile}
      />
      <div className={`scene-player-container ${collapsed ? "expanded" : ""}`}>
        {isPlayable(scene) ? (
          <ScenePlayer
            key="ScenePlayer"
            scene={playerScene ?? scene}
            hideScrubberOverride={hideScrubber}
            autoplay={autoplay || fileStartTime !== undefined}
            permitLoop={!continuePlaylist}
            // the scene before stays until the new one is loaded, and these
            // times aren't for it
            initialTimestamp={
              scene.id === id ? (fileStartTime ?? initialTimestamp) : undefined
            }
            endTime={scene.id === id ? initialEndstamp : undefined}
            sendSetTimestamp={getSetTimestamp}
            onComplete={onComplete}
            onNext={() => queueNext(true)}
            onPrevious={() => queuePrevious(true)}
            forceLoop={forceLoop}
          />
        ) : (
          <div className="VideoPlayer">
            <div
              className="video-wrapper scene-player-no-file"
              style={
                scene.paths.screenshot
                  ? { backgroundImage: `url("${scene.paths.screenshot}")` }
                  : undefined
              }
            >
              <span>
                <FormattedMessage id="scene_has_no_file" />
              </span>
            </div>
          </div>
        )}
      </div>
    </div>
  );
};

export default SceneLoader;
