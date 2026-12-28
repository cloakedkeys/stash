import React, { useContext, useMemo, useState } from "react";
import * as GQL from "src/core/generated-graphql";
import { SceneQueue } from "src/models/sceneQueue";
import { Button, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";

import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { OperationButton } from "src/components/Shared/OperationButton";
import {
  IScrapedScene,
  ISceneQueryResult,
  TaggerStateContext,
} from "../context";
import Config from "./Config";
import { TaggerScene } from "./TaggerScene";
import { SceneTaggerModals } from "./sceneTaggerModals";
import { SceneSearchResults } from "./StashSearchResult";
import { useConfigurationContext } from "src/hooks/Config";
import { useLightbox } from "src/hooks/Lightbox/hooks";
import { ConfigButton } from "../TaggerConfig";
import {
  StashBoxChange,
  StashBoxChangesControls,
  useStashBoxChanges,
} from "./StashBoxChangesPanel";
import { HiddenMatches, useRejectedMatches } from "./RejectedMatches";
import { isRejected, visibleResults } from "./matchRejections";

const Scene: React.FC<{
  scene: GQL.SlimSceneDataFragment;
  searchResult?: ISceneQueryResult;
  queue?: SceneQueue;
  index: number;
  showLightboxImage: (imagePath: string) => void;
  selected?: boolean;
  onSelectedChanged?: (selected: boolean, shiftKey: boolean) => void;
  change?: GQL.StashBoxSceneChangeResult;
  rejected?: Set<string>;
  onReject?: (result: IScrapedScene) => Promise<void>;
  onRestore?: (stashID: string) => Promise<unknown>;
}> = ({
  scene,
  searchResult,
  queue,
  index,
  showLightboxImage,
  selected,
  onSelectedChanged,
  change,
  rejected,
  onReject,
  onRestore,
}) => {
  const intl = useIntl();
  // "Show" is for one search: a new search hides them again
  const [shownFor, setShownFor] = useState<ISceneQueryResult>();
  const showRejected = !!searchResult && shownFor === searchResult;
  const { currentSource, doSceneQuery, doSceneFragmentScrape, loading } =
    useContext(TaggerStateContext);
  const { configuration } = useConfigurationContext();

  const cont = configuration?.interface.continuePlaylistDefault ?? false;

  const sceneLink = useMemo(
    () =>
      queue
        ? queue.makeLink(scene.id, { sceneIndex: index, continue: cont })
        : `/scenes/${scene.id}`,
    [queue, scene.id, index, cont]
  );

  const endpoint = currentSource?.sourceInput.stash_box_endpoint ?? undefined;
  // creating a performer, tag or studio replaces the results array of the
  // same search, so this follows the array, not the search
  const results = searchResult?.results;
  const typed = !!searchResult?.typed;
  const { shown, hidden } = useMemo(
    () =>
      visibleResults(results ?? [], rejected, endpoint, showRejected || typed),
    [results, rejected, endpoint, showRejected, typed]
  );

  const errorMessage = useMemo(() => {
    if (searchResult?.error) {
      return searchResult.error;
    } else if (searchResult && searchResult.results?.length === 0) {
      return intl.formatMessage({
        id: "component_tagger.results.match_failed_no_result",
      });
    }
  }, [intl, searchResult]);

  return (
    <TaggerScene
      loading={loading}
      scene={scene}
      url={sceneLink}
      errorMessage={errorMessage}
      doSceneQuery={
        currentSource?.supportSceneQuery
          ? async (v) => {
              await doSceneQuery(scene.id, v);
            }
          : undefined
      }
      scrapeSceneFragment={
        currentSource?.supportSceneFragment
          ? async () => {
              await doSceneFragmentScrape(scene.id);
            }
          : undefined
      }
      showLightboxImage={showLightboxImage}
      queue={queue}
      index={index}
      selected={selected}
      onSelectedChanged={onSelectedChanged}
    >
      {change && currentSource?.sourceInput.stash_box_endpoint && (
        <StashBoxChange
          scene={scene}
          endpoint={currentSource.sourceInput.stash_box_endpoint}
          result={change}
          onReview={(stashID) => doSceneQuery(scene.id, stashID)}
          disabled={loading}
        />
      )}
      {shown.length ? (
        <SceneSearchResults
          // a result that is hidden or shown again starts a fresh list, so
          // no result keeps the edits made to another
          key={shown.map((s) => s.remote_site_id).join()}
          scenes={shown}
          target={scene}
          rejection={
            endpoint && onReject && onRestore
              ? {
                  isRejected: (s) => isRejected(rejected, endpoint, s),
                  // the scene's own match can't be rejected
                  isMatched: (s) =>
                    scene.stash_ids.some(
                      (id) =>
                        id.endpoint === endpoint &&
                        id.stash_id === s.remote_site_id
                    ),
                  onReject,
                  onRestore,
                }
              : undefined
          }
        />
      ) : undefined}
      <HiddenMatches count={hidden} onShow={() => setShownFor(searchResult)} />
    </TaggerScene>
  );
};

interface ITaggerProps {
  scenes: GQL.SlimSceneDataFragment[];
  queue?: SceneQueue;
  selectedIds: Set<string>;
  onSelectChange: (id: string, selected: boolean, shiftKey: boolean) => void;
}

export const Tagger: React.FC<ITaggerProps> = ({
  scenes,
  queue,
  selectedIds,
  onSelectChange,
}) => {
  const {
    sources,
    setCurrentSource,
    currentSource,
    doMultiSceneFragmentScrape,
    stopMultiScrape,
    searchResults,
    loading,
    loadingMulti,
    multiError,
    submitFingerprints,
    pendingFingerprintCount,
    submittingFingerprints,
  } = useContext(TaggerStateContext);
  const [showConfig, setShowConfig] = useState(false);
  const [hideUnmatched, setHideUnmatched] = useState(false);

  const intl = useIntl();

  const stashBoxEndpoint =
    currentSource?.sourceInput.stash_box_endpoint ?? undefined;
  const changes = useStashBoxChanges(stashBoxEndpoint);
  const rejections = useRejectedMatches(
    scenes.map((s) => s.id),
    stashBoxEndpoint
  );

  const hasSelection = selectedIds.size > 0;

  function handleSourceSelect(e: React.ChangeEvent<HTMLSelectElement>) {
    setCurrentSource(sources!.find((s) => s.id === e.currentTarget.value));
  }

  function renderSourceSelector() {
    return (
      <Form.Group controlId="scraper">
        <Form.Label>
          <FormattedMessage id="component_tagger.config.source" />
        </Form.Label>
        <div>
          <Form.Control
            as="select"
            value={currentSource?.id}
            className="input-control"
            disabled={loading || !sources.length}
            onChange={handleSourceSelect}
          >
            {!sources.length && <option>No scraper sources</option>}
            {sources.map((i) => (
              <option value={i.id} key={i.id}>
                {i.displayName}
              </option>
            ))}
          </Form.Control>
        </div>
      </Form.Group>
    );
  }

  const [spriteImage, setSpriteImage] = useState<string | null>(null);
  const lightboxImage = useMemo(
    () => [{ paths: { thumbnail: spriteImage, image: spriteImage } }],
    [spriteImage]
  );
  const showLightbox = useLightbox({
    images: lightboxImage,
  });
  function showLightboxImage(imagePath: string) {
    setSpriteImage(imagePath);
    showLightbox({ images: lightboxImage });
  }

  const filteredScenes = useMemo(
    () =>
      !hideUnmatched
        ? scenes
        : scenes.filter(
            (s) =>
              visibleResults(
                searchResults[s.id]?.results ?? [],
                rejections.rejected.get(s.id),
                stashBoxEndpoint,
                !!searchResults[s.id]?.typed
              ).shown.length
          ),
    [
      scenes,
      searchResults,
      hideUnmatched,
      rejections.rejected,
      stashBoxEndpoint,
    ]
  );

  const toggleHideUnmatchedScenes = () => {
    setHideUnmatched(!hideUnmatched);
  };

  function maybeRenderShowHideUnmatchedButton() {
    if (Object.keys(searchResults).length) {
      return (
        <Button onClick={toggleHideUnmatchedScenes}>
          <FormattedMessage
            id="component_tagger.verb_toggle_unmatched"
            values={{
              toggle: (
                <FormattedMessage
                  id={`actions.${!hideUnmatched ? "hide" : "show"}`}
                />
              ),
            }}
          />
        </Button>
      );
    }
  }

  function maybeRenderSubmitFingerprintsButton() {
    if (pendingFingerprintCount) {
      return (
        <OperationButton
          className="ml-1"
          operation={submitFingerprints}
          disabled={loading || loadingMulti || submittingFingerprints}
        >
          <span>
            <FormattedMessage
              id="component_tagger.verb_submit_fp"
              values={{ fpCount: pendingFingerprintCount }}
            />
          </span>
        </OperationButton>
      );
    }
  }

  function renderFragmentScrapeButton() {
    if (!currentSource?.supportSceneFragment) {
      return;
    }

    // Use selected scenes if any, also on other pages, otherwise all scenes
    const idsToScrape = hasSelection
      ? Array.from(selectedIds)
      : scenes.map((s) => s.id);

    if (idsToScrape.length === 0) {
      return;
    }

    if (loadingMulti) {
      return (
        <Button
          className="ml-1"
          variant="danger"
          onClick={() => {
            stopMultiScrape();
          }}
        >
          <LoadingIndicator message="" inline small />
          <span className="ml-2">
            {intl.formatMessage({ id: "actions.stop" })}
          </span>
        </Button>
      );
    }

    // Change button text based on selection state
    const buttonTextId = hasSelection
      ? "component_tagger.verb_scrape_selected"
      : "component_tagger.verb_scrape_all";

    return (
      <div className="ml-1">
        <OperationButton
          disabled={loading}
          operation={async () => {
            await doMultiSceneFragmentScrape(idsToScrape);
          }}
        >
          {intl.formatMessage({ id: buttonTextId })}
        </OperationButton>
        {multiError && (
          <>
            <br />
            <b className="text-danger">{multiError}</b>
          </>
        )}
      </div>
    );
  }

  return (
    <SceneTaggerModals>
      <div className="tagger-container mx-md-auto">
        <div className="tagger-container-header">
          <div className="d-flex justify-content-between align-items-center flex-wrap">
            <div className="w-auto">{renderSourceSelector()}</div>
            <div className="d-flex">
              {maybeRenderShowHideUnmatchedButton()}
              {maybeRenderSubmitFingerprintsButton()}
              {stashBoxEndpoint && (
                <StashBoxChangesControls
                  changes={changes}
                  scenes={
                    hasSelection
                      ? scenes.filter((s) => selectedIds.has(s.id))
                      : scenes
                  }
                  disabled={loading || loadingMulti}
                />
              )}
              {renderFragmentScrapeButton()}
              <div className="ml-2">
                <ConfigButton
                  showConfig={showConfig}
                  onClick={() => setShowConfig(!showConfig)}
                />
              </div>
            </div>
          </div>
          <Config show={showConfig} />
        </div>
        <div>
          {filteredScenes.filter(changes.isShown).map((s) => (
            <Scene
              key={s.id}
              scene={s}
              searchResult={searchResults[s.id]}
              change={changes.results?.[s.id]}
              rejected={rejections.rejected.get(s.id)}
              onReject={(result) => rejections.wrongMatch(s, result)}
              onRestore={(stashID) => rejections.restore(s.id, stashID)}
              // where it is in the queue of the page, whatever is hidden
              index={scenes.indexOf(s)}
              showLightboxImage={showLightboxImage}
              queue={queue}
              selected={selectedIds.has(s.id)}
              onSelectedChanged={(selected, shiftKey) =>
                onSelectChange(s.id, selected, shiftKey)
              }
            />
          ))}
        </div>
        {rejections.reportDialog}
      </div>
    </SceneTaggerModals>
  );
};
