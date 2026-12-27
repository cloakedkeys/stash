import React, {
  KeyboardEvent,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import videojs from "video.js";
import type VideoJsPlayer from "video.js/dist/types/player";
// VHS can't play Stash's WebM DASH segments, so DASH still goes through dash.js
import "videojs-contrib-dash";
import "videojs-mobile-ui";
import { UAParser } from "ua-parser-js";
import "./live";
import "./PlaylistButtons";
import "./source-selector";
import "./persist-volume";
import "./autostart-button";
import MarkersPlugin, { type IMarker } from "./markers";
void MarkersPlugin;
import "./vtt-thumbnails";
import "./deferred-touch-seek";
import "./big-buttons";
import "./ab-loop-toggle";
import "./ab-loop-range";
import { getMarkerLoop } from "./marker-loop";
import "./track-activity";
import "./vrmode";
import { getAutoVRType, getFileVRType, VRType } from "./vr-types";
import "./media-session";
import "./wake-sentinel";
import cx from "classnames";
import {
  useSceneSaveActivity,
  useSceneIncrementPlayCount,
  useConfigureInterface,
  useSystemStatus,
} from "src/core/StashService";

import * as GQL from "src/core/generated-graphql";
import { ScenePlayerScrubber } from "./ScenePlayerScrubber";
import { useConfigurationContext } from "src/hooks/Config";
import {
  ConnectionState,
  InteractiveContext,
} from "src/hooks/Interactive/context";
import { SceneInteractiveStatus } from "src/hooks/Interactive/status";
import {
  canonicalLanguageCode,
  getDefaultCaptionLanguage,
  hasSavedCaptionStyle,
  languageName,
  sortCaptions,
} from "src/utils/caption";
import { isPartScene, scenePlaybackDuration } from "src/utils/scenePlayback";
import { VIDEO_PLAYER_ID } from "./util";
import { objectTitle } from "src/core/files";
import {
  pickCastSource,
  pickLanIPv4,
  rewriteCastUrl,
} from "src/utils/castMedia";

// @ts-expect-error
import airplay from "@silvermine/videojs-airplay";
// @ts-expect-error
import chromecast from "@silvermine/videojs-chromecast";
import { registerStashChromecastTech } from "./chromecast-tech";
import abLoopPlugin from "videojs-abloop";
import ScreenUtils from "src/utils/screen";
import { useHasVRTag } from "src/hooks/useVRTags";
import { PatchComponent } from "src/patch";

// register videojs plugins
airplay(videojs);
chromecast(videojs);
registerStashChromecastTech();
abLoopPlugin(window, videojs);

interface ICastLoadRequest {
  media: { contentId: string; contentType: string };
}

const castSdkUrl =
  "https://www.gstatic.com/cv/js/sender/v1/cast_sender.js?loadCastFramework=1";

// Added once and never removed, so a cast keeps going when the player is rebuilt.
function loadCastSdk() {
  if (document.querySelector(`script[src="${castSdkUrl}"]`)) return;

  const script = document.createElement("script");
  script.src = castSdkUrl;
  document.head.appendChild(script);
}

function handleHotkeys(player: VideoJsPlayer, event: globalThis.KeyboardEvent) {
  function seekStep(step: number) {
    const time = player.currentTime() + step;
    const duration = player.duration();
    if (time < 0) {
      player.currentTime(0);
    } else if (time < duration) {
      player.currentTime(time);
    } else {
      player.currentTime(duration);
    }
  }

  function seekPercent(percent: number) {
    const duration = player.duration();
    const time = duration * percent;
    player.currentTime(time);
  }

  function seekPercentRelative(percent: number) {
    const duration = player.duration();
    const currentTime = player.currentTime();
    const time = currentTime + duration * percent;
    if (time > duration) return;
    player.currentTime(time);
  }

  function toggleABLooping() {
    const opts = player.abLoopPlugin.getOptions();
    if (!opts.start) {
      opts.start = player.currentTime();
    } else if (!opts.end) {
      opts.end = player.currentTime();
      opts.enabled = true;
    } else {
      opts.start = 0;
      opts.end = 0;
      opts.enabled = false;
    }
    player.abLoopPlugin.setOptions(opts);
  }

  let seekFactor = 10;
  if (event.shiftKey) {
    seekFactor = 5;
  } else if (event.ctrlKey || event.altKey) {
    seekFactor = 60;
  }
  switch (event.which) {
    case 39: // right arrow
      seekStep(seekFactor);
      break;
    case 37: // left arrow
      seekStep(-seekFactor);
      break;
  }

  // toggle player looping with shift+l
  if (event.shiftKey && event.which === 76) {
    player.loop(!player.loop());
    return;
  }

  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
    return;
  }

  const skipButtons = player.skipButtons();
  if (skipButtons) {
    // handle multimedia keys - routed through handleForward/handleBackward
    // (rather than calling onNext/onPrevious directly) so this also resets
    // an active AB loop, same as clicking the skip buttons does
    switch (event.key) {
      case "MediaTrackNext":
        if (!skipButtons.onNext) return;
        skipButtons.handleForward();
        break;
      case "MediaTrackPrevious":
        if (!skipButtons.onPrevious) return;
        skipButtons.handleBackward();
        break;
      // MediaPlayPause handled by videojs
    }
  }

  switch (event.which) {
    case 32: // space
    case 13: // enter
      if (player.paused()) player.play();
      else player.pause();
      break;
    case 77: // m
      player.muted(!player.muted());
      break;
    case 70: // f
      if (player.isFullscreen()) player.exitFullscreen();
      else player.requestFullscreen();
      break;
    case 76: // l
      toggleABLooping();
      break;
    case 38: // up arrow
      player.volume(player.volume() + 0.1);
      break;
    case 40: // down arrow
      player.volume(player.volume() - 0.1);
      break;
    case 48: // 0
      player.currentTime(0);
      break;
    case 49: // 1
      seekPercent(0.1);
      break;
    case 50: // 2
      seekPercent(0.2);
      break;
    case 51: // 3
      seekPercent(0.3);
      break;
    case 52: // 4
      seekPercent(0.4);
      break;
    case 53: // 5
      seekPercent(0.5);
      break;
    case 54: // 6
      seekPercent(0.6);
      break;
    case 55: // 7
      seekPercent(0.7);
      break;
    case 56: // 8
      seekPercent(0.8);
      break;
    case 57: // 9
      seekPercent(0.9);
      break;
    case 221: // ]
      seekPercentRelative(0.1);
      break;
    case 219: // [
      seekPercentRelative(-0.1);
      break;
  }
}

type MarkerFragment = Pick<GQL.SceneMarker, "title" | "seconds"> & {
  primary_tag: Pick<GQL.Tag, "name">;
  tags: Array<Pick<GQL.Tag, "name">>;
};

type FileFingerprint = Pick<GQL.Fingerprint, "type" | "value">;

// True if every fingerprint type present in both matches. Comparing only
// shared types avoids false positives from a type added later (e.g.
// phash) or mtime/size drifting without content changing. Two empty
// sets count as matching too, so an unfingerprinted file doesn't
// re-trigger on every re-render.
function fingerprintsMatch(a: FileFingerprint[], b: FileFingerprint[]) {
  if (a.length === 0 && b.length === 0) {
    return true;
  }
  let sawCommonType = false;
  for (const fp of a) {
    const match = b.find((other) => other.type === fp.type);
    if (!match) continue;
    if (match.value !== fp.value) return false;
    sawCommonType = true;
  }
  return sawCommonType;
}

function getMarkerTitle(marker: MarkerFragment) {
  if (marker.title) {
    return marker.title;
  }

  let ret = marker.primary_tag.name;
  if (marker.tags.length) {
    ret += `, ${marker.tags.map((t) => t.name).join(", ")}`;
  }

  return ret;
}

interface IScenePlayerProps {
  scene: GQL.SceneDataFragment;
  hideScrubberOverride: boolean;
  autoplay?: boolean;
  permitLoop?: boolean;
  /** From the link, undefined if it has none */
  initialTimestamp?: number;
  forceLoop?: boolean;
  endTime?: number | null;
  sendSetTimestamp: (setTimestamp: (value: number) => void) => void;
  onComplete: () => void;
  onNext: () => void;
  onPrevious: () => void;
}

export const ScenePlayer: React.FC<IScenePlayerProps> = PatchComponent(
  "ScenePlayer",
  ({
    scene,
    hideScrubberOverride,
    autoplay,
    permitLoop = true,
    initialTimestamp: _initialTimestamp,
    forceLoop,
    endTime,
    sendSetTimestamp,
    onComplete,
    onNext,
    onPrevious,
  }) => {
    const isPart = isPartScene(scene);
    const interactive = !isPart && scene.interactive;
    const { data: embeddedCaptions, error: embeddedCaptionsError } =
      GQL.useSceneEmbeddedCaptionsQuery({
        variables: { id: scene.id },
        fetchPolicy: "no-cache",
        skip: isPart,
      });

    useEffect(() => {
      if (embeddedCaptionsError) {
        console.error(
          "Failed to load embedded captions",
          embeddedCaptionsError
        );
      }
    }, [embeddedCaptionsError]);

    const { configuration } = useConfigurationContext();
    const interfaceConfig = configuration?.interface;
    const uiConfig = configuration?.ui;
    const { data: systemStatus } = useSystemStatus();
    const lanIp = pickLanIPv4(systemStatus?.systemStatus.localIPs);
    const videoRef = useRef<HTMLDivElement>(null);
    const [_player, setPlayer] = useState<VideoJsPlayer>();
    const loadedSource = useRef<{
      sceneId: string;
      fingerprints: FileFingerprint[];
      startTime: number | null | undefined;
      endTime: number | null | undefined;
    }>();
    const [sceneSaveActivity] = useSceneSaveActivity();
    const [sceneIncrementPlayCount] = useSceneIncrementPlayCount();
    const [updateInterfaceConfig] = useConfigureInterface();

    const [time, setTime] = useState(0);
    const [ready, setReady] = useState(false);
    const [loadedSceneID, setLoadedSceneID] = useState<string>();

    const {
      interactive: interactiveClient,
      uploadScript,
      currentScript,
      initialised: interactiveInitialised,
      state: interactiveState,
    } = React.useContext(InteractiveContext);

    const [fullscreen, setFullscreen] = useState(false);
    const [showScrubber, setShowScrubber] = useState(false);

    const started = useRef(false);
    const auto = useRef(false);
    // durable autostart intent: unlike `auto`, this is not consumed by the
    // one-shot play effect, so it survives source failover (e.g. transcode fallback)
    const autostartIntent = useRef(false);
    const interactiveReady = useRef(false);
    const minimumPlayPercent = uiConfig?.minimumPlayPercent ?? 0;
    const trackActivity = uiConfig?.trackActivity ?? true;
    const captionLanguage = uiConfig?.captionLanguage;
    const hasVRTag = useHasVRTag(scene.tags);
    const vrAutoType = uiConfig?.vrAutoType;

    useEffect(() => {
      if (uiConfig?.enableChromecast) loadCastSdk();
    }, [uiConfig?.enableChromecast]);

    const file = useMemo(
      () => (scene.files.length > 0 ? scene.files[0] : undefined),
      [scene]
    );

    // Read by the Chromecast tech when it loads media, long after the player was created.
    const castScene = useRef({ scene, file, lanIp });
    castScene.current = { scene, file, lanIp };

    const duration = scenePlaybackDuration(scene, file?.duration ?? 0);
    const maxLoopDuration = interfaceConfig?.maximumLoopDuration ?? 0;
    const looping = useMemo(
      () =>
        !!forceLoop ||
        (!!duration &&
          permitLoop &&
          maxLoopDuration !== 0 &&
          duration < maxLoopDuration),
      [duration, permitLoop, maxLoopDuration, forceLoop]
    );

    const getPlayer = useCallback(() => {
      if (!_player) return null;
      if (_player.isDisposed()) return null;
      return _player;
    }, [_player]);

    useEffect(() => {
      if (hideScrubberOverride || fullscreen) {
        setShowScrubber(false);
        return;
      }

      const onResize = () => {
        const show = window.innerHeight >= 450 && !ScreenUtils.isMobile();
        setShowScrubber(show);
      };
      onResize();

      window.addEventListener("resize", onResize);

      return () => window.removeEventListener("resize", onResize);
    }, [hideScrubberOverride, fullscreen]);

    useEffect(() => {
      sendSetTimestamp((value: number) => {
        const player = getPlayer();
        if (player && value >= 0) {
          if (player.hasStarted() && player.paused()) {
            player.currentTime(value);
          } else {
            player.play()?.then(() => {
              player.currentTime(value);
            });
          }
        }
      });

      return () => sendSetTimestamp(() => {});
    }, [sendSetTimestamp, getPlayer]);

    // Initialize VideoJS player
    useEffect(() => {
      const options = {
        id: VIDEO_PLAYER_ID,
        controls: true,
        controlBar: {
          pictureInPictureToggle: false,
          volumePanel: {
            inline: false,
          },
          chaptersButton: false,
          // current/total time show inline ("0:03 / 0:11") in the button
          // row on desktop as normal; on mobile styles.scss repositions
          // them to float either side of the progress bar instead, where
          // remaining-time/divider aren't needed
          remainingTimeDisplay: false,
          skipButtons: {
            forward: 10,
            backward: 10,
          },
        },
        // remember the style the user chose for captions, in this browser
        persistTextTrackSettings: true,
        html5: {
          preloadTextTracks: false,
          dash: {
            updateSettings: [
              {
                streaming: {
                  buffer: {
                    bufferTimeAtTopQuality: 30,
                    bufferTimeAtTopQualityLongForm: 30,
                  },
                  gaps: {
                    jumpGaps: false,
                    jumpLargeGaps: false,
                  },
                },
              },
            ],
          },
        },
        nativeControlsForTouch: false,
        playbackRates: [0.25, 0.5, 0.75, 1, 1.25, 1.5, 1.75, 2],
        inactivityTimeout: 700,
        preload: "none",
        playsinline: true,
        techOrder: ["chromecast", "html5"],
        chromecast: {
          requestTitleFn: () => objectTitle(castScene.current.scene),
          // The tech sends the stream the browser is playing, at an address only this machine can resolve.
          modifyLoadRequestFn: (request: ICastLoadRequest) => {
            const cast = castScene.current;
            const source = pickCastSource(cast.scene.sceneStreams, cast.file);
            if (source) {
              request.media.contentId = rewriteCastUrl(source.url, cast.lanIp);
              request.media.contentType = source.contentType;
            }
            return request;
          },
        },
        userActions: {
          hotkeys: function (
            this: VideoJsPlayer,
            event: globalThis.KeyboardEvent
          ) {
            handleHotkeys(this, event);
          },
        },
        plugins: {
          airPlay: {
            addButtonToControlBar: uiConfig?.enableChromecast ?? false,
          },
          chromecast: {},
          vttThumbnails: {
            showTimestamp: true,
          },
          markers: {},
          sourceSelector: {},
          persistVolume: {},
          // bigButtons is the floating play/pause + jog (+ AB-loop
          // start/end, when enabled) overlay, shown only on mobile widths
          // in styles.scss; on desktop these stay as regular control-bar
          // buttons instead
          bigButtons: {
            showAbLoop: uiConfig?.showAbLoopControls ?? false,
          },
          // Stash's playlist next/previous buttons, not v8's controlBar.skipButtons
          skipButtons: {},
          trackActivity: {},
          vrMenu: {},
          autostartButton: {
            enabled: interfaceConfig?.autostartVideo ?? false,
          },
          abLoopPlugin: {
            start: 0,
            end: false,
            enabled: false,
            loopIfBeforeStart: true,
            loopIfAfterEnd: true,
            pauseAfterLooping: false,
            pauseBeforeLooping: false,
            createButtons: uiConfig?.showAbLoopControls ?? false,
          },
          // icon-only enable/disable toggle, shown on mobile in place of
          // the vendor plugin's own "LOOP ON"/"Loop off" text button above
          // (hidden there via styles.scss) - see ab-loop-toggle.ts for why
          // that button can't just be re-skinned in place
          abLoopToggle: {
            enabled: uiConfig?.showAbLoopControls ?? false,
          },
          // highlights the active AB-loop range on the progress bar
          abLoopRange: {
            enabled: uiConfig?.showAbLoopControls ?? false,
          },
          mediaSession: {},
          wakeSentinel: {},
        },
      };

      const videoEl = document.createElement("video-js");
      videoEl.setAttribute("data-vjs-player", "true");
      videoEl.setAttribute("crossorigin", "anonymous");
      videoEl.classList.add("vjs-big-play-centered");
      videoRef.current!.appendChild(videoEl);

      const vjs = videojs(videoEl, options);

      // bridge AB-loop option changes (from any source: this menu, the "L"
      // hotkey, marker clicks elsewhere) onto a player event, since the
      // vendor plugin has no other change-notification hook. ab-loop-toggle.ts
      // and ab-loop-range.ts listen for this to keep their state in sync.
      // Also mirror "enabled" onto a player-level class: styles.scss uses it
      // to keep the mobile start/end buttons hidden until looping is
      // actually on (see big-buttons.ts's AbBoundButton).
      vjs.abLoopPlugin.onOptionsChange = (_details, api, player) => {
        player.toggleClass("vjs-ab-loop-enabled", api.getOptions().enabled);
        player.trigger("abloopchange");
      };

      // swap the fullscreen toggle and the AB-loop enable/disable button:
      // the vendor plugin just appends its buttons at the end of the
      // control bar (after fullscreen), unlike every other custom button
      // here which inserts itself before fullscreen - so fullscreen ends
      // up stranded in the middle. Queued via ready() so it runs after the
      // vendor plugin's own (also ready()-deferred) button creation.
      vjs.ready(() => {
        const controlBarEl = vjs.controlBar.el();
        const fullscreenEl = vjs.controlBar.getChild("fullscreenToggle")?.el();
        const toggleEl = controlBarEl.querySelector(".abLoopButton.enabled");
        if (!fullscreenEl || !toggleEl) return;

        const marker = document.createComment("");
        controlBarEl.insertBefore(marker, toggleEl);
        controlBarEl.insertBefore(toggleEl, fullscreenEl);
        controlBarEl.insertBefore(fullscreenEl, marker);
        marker.remove();

        // the vendor plugin's own Start/End/Loop buttons bind their click
        // handler with a plain .on('click', ...) and never stop propagation,
        // unlike every custom button in this file (see AbBoundButton,
        // AbLoopToggleButton) - so a tap on them also reaches whatever's
        // listening underneath (videojs-mobile-ui's tap-to-toggle-controls/
        // play-pause handling). On touch this compounds with the browser's
        // own delayed touch->click compatibility event, which can fire a
        // second, separate click after ours - together producing the
        // toggles-twice/also-pauses-the-video behavior these buttons are
        // known for on touch. Intercept touchend directly (stopping that
        // delayed click from ever happening, and stopping propagation
        // before it reaches anything else) and fire exactly one clean click.
        const vendorAbLoopButtonEls =
          controlBarEl.querySelectorAll<HTMLElement>(
            ".abLoopButton.enabled, .abLoopButton.start, .abLoopButton.end"
          );
        vendorAbLoopButtonEls.forEach((btnEl) => {
          btnEl.addEventListener("click", (e) => e.stopPropagation());
          btnEl.addEventListener(
            "touchend",
            (e) => {
              e.preventDefault();
              e.stopPropagation();
              btnEl.click();
            },
            { passive: false }
          );
        });
      });

      /* biome-ignore lint/suspicious/noExplicitAny: intentional */
      const settings = (vjs as any).textTrackSettings;
      if (!hasSavedCaptionStyle()) {
        settings.setValues({
          backgroundColor: "#000",
          backgroundOpacity: "0.5",
        });
      }
      settings.updateDisplay();

      vjs.focus();
      setPlayer(vjs);

      // Video player destructor
      return () => {
        vjs.dispose();
        videoEl.remove();
        setPlayer(undefined);

        // reset to force reload sources
        loadedSource.current = undefined;
      };
      // empty deps - only init once
      // showAbLoopControls is necessary to re-init the player when the config changes
      // Note: interfaceConfig?.autostartVideo is intentionally excluded to prevent
      // player re-initialization when toggling autostart (which would interrupt playback)
      // XXbiome-ignore lint/correctness/useExhaustiveDependencies: intentional
    }, [
      uiConfig?.showAbLoopControls,
      uiConfig?.enableChromecast,
      interfaceConfig?.autostartVideo,
    ]);

    useEffect(() => {
      const player = getPlayer();
      if (!player) return;
      const skipButtons = player.skipButtons();
      skipButtons.setForwardHandler(onNext);
      skipButtons.setBackwardHandler(onPrevious);
    }, [getPlayer, onNext, onPrevious]);

    useEffect(() => {
      if (interactive && interactiveInitialised) {
        interactiveReady.current = false;
        uploadScript(
          scene.paths.funscript || "",
          scene.paths.interactive_csv || undefined
        ).then(() => {
          interactiveReady.current = true;
        });
      }
    }, [
      uploadScript,
      interactiveInitialised,
      interactive,
      scene.paths.funscript,
      scene.paths.interactive_csv,
    ]);

    // play the script if video started before script upload finished
    useEffect(() => {
      if (isPart || interactiveState !== ConnectionState.Ready) return;
      const player = getPlayer();
      if (!player || player.paused()) return;
      interactiveClient.ensurePlaying(player.currentTime());
    }, [isPart, interactiveState, getPlayer, interactiveClient]);

    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      const fileType = getFileVRType(scene.files[0]);
      const isVRFile = !!fileType && fileType !== VRType.Off;
      player.vrMenu().setShowButton(hasVRTag || isVRFile);
    }, [getPlayer, scene, hasVRTag]);

    // Open a VR scene in its mode, if that's turned on. This has to come after
    // the button, and only once for a scene, to keep what the user chooses.
    // biome-ignore lint/correctness/useExhaustiveDependencies: scene also changes when it's edited or played
    useEffect(() => {
      const type = getAutoVRType(scene.files[0], hasVRTag, vrAutoType);
      if (type) getPlayer()?.vrMenu().setType(type);
    }, [getPlayer, scene.id, hasVRTag, vrAutoType]);

    // These controls belong to the scene, not to a source or queue entry.
    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      player.defaultPlaybackRate(1);
      player.playbackRate(1);
      const options = player.abLoopPlugin.getOptions();
      player.abLoopPlugin.setOptions({
        ...options,
        start: 0,
        end: false,
        enabled: false,
      });

      const onLoaded = () => setLoadedSceneID(scene.id);
      player.one("loadedmetadata", onLoaded);
      return () => {
        player.off("loadedmetadata", onLoaded);
        setLoadedSceneID(undefined);
      };
    }, [getPlayer, scene.id]);

    // Loop a marker when it's opened, if that's turned on. It has to wait for the
    // video, since the loop is cut off at the end of the one that's loaded. This
    // also runs when moving to another marker of the scene.
    const loopMarkers = uiConfig?.loopMarkers;
    const showAbLoopControls = uiConfig?.showAbLoopControls;
    useEffect(() => {
      const player = getPlayer();
      if (!player || !loopMarkers || loadedSceneID !== scene.id) return;

      const loop = getMarkerLoop(_initialTimestamp, endTime, {
        loopMarkers,
        showAbLoopControls,
      });
      player.abLoopPlugin.setOptions({
        ...player.abLoopPlugin.getOptions(),
        ...(loop ?? { start: 0, end: false, enabled: false }),
      });
    }, [
      getPlayer,
      scene.id,
      loadedSceneID,
      _initialTimestamp,
      endTime,
      loopMarkers,
      showAbLoopControls,
    ]);

    // Player event handlers
    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      function canplay(this: VideoJsPlayer) {
        // if we're seeking before starting, don't set the initial timestamp
        // when starting from the beginning, there is a small delay before the event
        // is triggered, so we can't just check if the time is 0
        if (this.currentTime() >= 0.1) {
          return;
        }
      }

      function playing(this: VideoJsPlayer) {
        // This still runs even if autoplay failed on Safari,
        // only set flag if actually playing
        if (!started.current && !this.paused()) {
          started.current = true;
        }
      }

      function loadstart(this: VideoJsPlayer) {
        setReady(true);
      }

      function fullscreenchange(this: VideoJsPlayer) {
        setFullscreen(this.isFullscreen());
      }

      player.on("canplay", canplay);
      player.on("playing", playing);
      player.on("loadstart", loadstart);
      player.on("fullscreenchange", fullscreenchange);

      return () => {
        player.off("canplay", canplay);
        player.off("playing", playing);
        player.off("loadstart", loadstart);
        player.off("fullscreenchange", fullscreenchange);
      };
    }, [getPlayer]);

    // delay before second play event after a play event to adjust for video player issues
    const DELAY_FOR_SECOND_PLAY_MS = 1000;
    const playingTimer = useRef<number>();

    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      function playing(this: VideoJsPlayer) {
        if (interactive && interactiveReady.current) {
          interactiveClient.play(this.currentTime());
          // trigger a second script play event to adjust for video player issues
          window.clearTimeout(playingTimer.current);
          playingTimer.current = window.setTimeout(() => {
            if (this.paused()) return;
            interactiveClient.play(this.currentTime());
          }, DELAY_FOR_SECOND_PLAY_MS);
        }
      }

      function pause(this: VideoJsPlayer) {
        interactiveClient.pause();
      }

      function timeupdate(this: VideoJsPlayer) {
        if (this.paused()) return;
        setTime(this.currentTime());
      }

      player.on("playing", playing);
      player.on("pause", pause);
      player.on("timeupdate", timeupdate);

      return () => {
        player.off("playing", playing);
        player.off("pause", pause);
        player.off("timeupdate", timeupdate);
        window.clearTimeout(playingTimer.current);
      };
    }, [getPlayer, interactiveClient, interactive]);

    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      // don't re-initialise unless the scene changed, or the file was
      // edited in place under the same scene id (fingerprints differ)
      if (!file) return;
      if (
        loadedSource.current?.sceneId === scene.id &&
        fingerprintsMatch(
          file.fingerprints,
          loadedSource.current.fingerprints
        ) &&
        loadedSource.current.startTime === scene.start_time &&
        loadedSource.current.endTime === scene.end_time
      )
        return;

      loadedSource.current = {
        sceneId: scene.id,
        fingerprints: file.fingerprints,
        startTime: scene.start_time,
        endTime: scene.end_time,
      };

      setReady(false);

      // reset on new scene
      player.trackActivity().reset();

      // always stop the interactive client on initialisation
      interactiveClient.pause();

      const isSafari = UAParser().browser.name?.includes("Safari");
      const isLandscape = !!(
        file.height &&
        file.width &&
        file.width > file.height
      );
      const mobileUiOptions = {
        fullscreen: {
          enterOnRotate: true,
          exitOnRotate: true,
          lockOnRotate: true,
          lockToLandscapeOnEnter: uiConfig?.disableMobileMediaAutoRotateEnabled
            ? false
            : isLandscape,
        },
        touchControls: {
          disabled: true,
        },
      };
      if (!isSafari) {
        player.mobileUi(mobileUiOptions);
      }

      function isDirect(src: URL) {
        return (
          src.pathname.endsWith("/stream") ||
          src.pathname.endsWith("/stream.mpd") ||
          src.pathname.endsWith("/stream.m3u8")
        );
      }

      const sourceSelector = player.sourceSelector();
      sourceSelector.setSources(
        scene.sceneStreams
          .filter((stream) => {
            const src = new URL(stream.url);
            const isFileTranscode = !isDirect(src);

            return !(isFileTranscode && isSafari);
          })
          .map((stream) => {
            const src = new URL(stream.url);

            return {
              src: stream.url,
              type: stream.mime_type ?? undefined,
              label: stream.label ?? undefined,
              streamType: stream.stream_type ?? undefined,
              resolution: stream.resolution ?? undefined,
              offset: !isDirect(src),
              duration,
            };
          }),
        uiConfig?.defaultStreamType,
        uiConfig?.defaultStreamingResolution,
        scene.paths.stream
      );

      const alwaysStartFromBeginning =
        uiConfig?.alwaysStartFromBeginning ?? false;
      const resumeTime = scene.resume_time ?? 0;

      let startPosition = _initialTimestamp ?? 0;
      if (
        _initialTimestamp === undefined &&
        !alwaysStartFromBeginning &&
        duration > resumeTime
      ) {
        startPosition = resumeTime;
      }

      if (isPart && (startPosition < 0 || startPosition >= duration)) {
        startPosition = 0;
      }
      setTime(startPosition);

      player.load();
      player.focus();

      // Check the autostart button plugin for user preference
      const autostartButton = player.autostartButton();
      const buttonEnabled = autostartButton.getEnabled();
      auto.current =
        autoplay ||
        buttonEnabled ||
        (interfaceConfig?.autostartVideo ?? false) ||
        _initialTimestamp !== undefined;
      autostartIntent.current = auto.current;

      // let the source selector know whether playback is intended, so it doesn't
      // auto-start during source failover/preload (e.g. transcode fallback in Safari).
      // uses autostartIntent (not auto) because auto is cleared by the one-shot play
      // effect before failover occurs; started covers mid-playback source swaps.
      sourceSelector.setShouldAutoplay(
        () => autostartIntent.current || started.current
      );

      player.ready(() => {
        player.vttThumbnails().src(scene.paths.vtt ?? null);

        // the browser keeps a pending start position from a previous source
        // that never loaded, so reset it when this scene starts from 0
        if (startPosition || player.currentTime() !== 0) {
          player.currentTime(startPosition);
        }
      });

      started.current = false;
    }, [
      getPlayer,
      file,
      scene,
      interactiveClient,
      autoplay,
      interfaceConfig?.autostartVideo,
      uiConfig?.alwaysStartFromBeginning,
      uiConfig?.disableMobileMediaAutoRotateEnabled,
      uiConfig?.defaultStreamType,
      uiConfig?.defaultStreamingResolution,
      _initialTimestamp,
      duration,
      isPart,
    ]);

    useEffect(() => {
      const player = getPlayer();
      if (
        !player ||
        isPart ||
        (!embeddedCaptionsError &&
          embeddedCaptions?.findScene?.id !== scene.id) ||
        loadedSource.current?.sceneId !== scene.id ||
        !scene.paths.caption
      )
        return;

      // Wait for the embedded lookup (including failure) before selecting among
      // all captions, so an early default cannot replace a saved language.
      const sourceSelector = player.sourceSelector();
      const defaultLanguage = getDefaultCaptionLanguage(
        captionLanguage,
        window.navigator.language
      );
      const isDefaultLanguage = (code: string) =>
        !!defaultLanguage && canonicalLanguageCode(code) === defaultLanguage;
      let hasDefault = false;

      if (scene.paths.caption && scene.captions && scene.captions.length > 0) {
        // the first one in the language to turn on is the default
        for (const caption of sortCaptions(scene.captions)) {
          const lang = caption.language_code;
          const label = languageName(lang) + " (" + caption.caption_type + ")";
          const setAsDefault = !hasDefault && isDefaultLanguage(lang);
          if (setAsDefault) {
            hasDefault = true;
          }
          const captionURL = new URL(scene.paths.caption, window.location.href);
          captionURL.searchParams.set("lang", lang);
          captionURL.searchParams.set("type", caption.caption_type);
          if (
            sourceSelector.textTracks.some(
              (existing) => existing.src === captionURL.toString()
            )
          )
            continue;

          sourceSelector.addTextTrack(
            {
              src: captionURL.toString(),
              kind: "captions",
              srclang: lang,
              label: label,
              default: setAsDefault,
            },
            false
          );
        }
      }

      const embeddedTracks = embeddedCaptionsError
        ? []
        : (embeddedCaptions?.findScene?.embedded_captions ?? []);
      for (const track of embeddedTracks) {
        const captionURL = new URL(scene.paths.caption, window.location.href);
        captionURL.searchParams.set("stream", String(track.stream_index));
        if (
          sourceSelector.textTracks.some(
            (existing) => existing.src === captionURL.toString()
          )
        )
          continue;

        const lang = track.language_code || "und";
        const language = languageName(lang);
        const title = track.title ? " - " + track.title : "";
        // these have to be extracted first, so the browser's language isn't
        // enough to turn one on
        const setAsDefault =
          !hasDefault && !!captionLanguage && isDefaultLanguage(lang);
        if (setAsDefault) {
          hasDefault = true;
        }
        sourceSelector.addTextTrack(
          {
            src: captionURL.toString(),
            kind: "captions",
            srclang: lang,
            label:
              language +
              title +
              " (" +
              track.codec +
              ", #" +
              track.stream_index +
              ")",
            default: setAsDefault,
          },
          false
        );
      }
      sourceSelector.selectTextTrack();
    }, [
      getPlayer,
      scene,
      embeddedCaptions,
      embeddedCaptionsError,
      isPart,
      captionLanguage,
    ]);

    useEffect(() => {
      return () => {
        // stop the interactive client on unmount
        interactiveClient.pause();
      };
    }, [interactiveClient]);

    const loadMarkers = useCallback(() => {
      const player = getPlayer();
      if (!player) return;

      const markerData = scene.scene_markers.map((marker) => ({
        title: getMarkerTitle(marker),
        seconds: marker.seconds,
        end_seconds: marker.end_seconds ?? null,
        primaryTag: marker.primary_tag,
      }));

      const markers = player!.markers();

      const uniqueTagNames = markerData
        .map((marker) => marker.primaryTag.name)
        .filter((value, index, self) => self.indexOf(value) === index);

      // Wait for colors
      markers.findColors(uniqueTagNames);

      const showRangeTags = uiConfig?.showRangeMarkers ?? true;
      const timestampMarkers: IMarker[] = [];
      const rangeMarkers: IMarker[] = [];

      if (!showRangeTags) {
        for (const marker of markerData) {
          timestampMarkers.push(marker);
        }
      } else {
        for (const marker of markerData) {
          if (marker.end_seconds === null) {
            timestampMarkers.push(marker);
          } else {
            rangeMarkers.push(marker);
          }
        }
      }

      requestAnimationFrame(() => {
        markers.addDotMarkers(timestampMarkers);
        markers.addRangeMarkers(rangeMarkers);
      });
    }, [getPlayer, scene, uiConfig]);

    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      if (scene.paths.screenshot) {
        player.poster(scene.paths.screenshot);
      } else {
        player.poster("");
      }

      // Define the event handler outside the useEffect
      const handleLoadMetadata = () => {
        loadMarkers();
      };

      // Ensure markers are added after player is fully ready and sources are loaded
      if (player.readyState() >= 1) {
        loadMarkers();
      } else {
        player.on("loadedmetadata", handleLoadMetadata);
      }

      return () => {
        player.off("loadedmetadata", handleLoadMetadata);
        const markers = player!.markers();
        markers.clearMarkers();
      };
    }, [getPlayer, scene, loadMarkers]);

    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      async function saveActivity(resumeTime: number, playDuration: number) {
        if (!scene.id) return;

        await sceneSaveActivity({
          variables: {
            id: scene.id,
            playDuration,
            resume_time: resumeTime,
          },
        });
      }

      async function incrementPlayCount() {
        if (!scene.id) return;

        await sceneIncrementPlayCount({
          variables: {
            id: scene.id,
          },
        });
      }

      const activity = player.trackActivity();
      activity.saveActivity = saveActivity;
      activity.incrementPlayCount = incrementPlayCount;
      activity.minimumPlayPercent = minimumPlayPercent;
      activity.setEnabled(trackActivity);
    }, [
      getPlayer,
      scene,
      trackActivity,
      minimumPlayPercent,
      sceneIncrementPlayCount,
      sceneSaveActivity,
    ]);

    // Sync autostart button with config changes
    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      async function updateAutoStart(enabled: boolean) {
        await updateInterfaceConfig({
          variables: {
            input: {
              autostartVideo: enabled,
            },
          },
        });
      }

      const autostartButton = player.autostartButton();
      if (autostartButton) {
        autostartButton.syncWithConfig(
          interfaceConfig?.autostartVideo ?? false
        );
        autostartButton.updateAutoStart = updateAutoStart;
      }
    }, [getPlayer, updateInterfaceConfig, interfaceConfig?.autostartVideo]);

    // biome-ignore lint/correctness/useExhaustiveDependencies: explicitly want to apply looping again whenever the scene changes
    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      player.loop(looping);
      interactiveClient.setLooping(looping);
    }, [getPlayer, interactiveClient, looping, scene.id]);

    useEffect(() => {
      const player = getPlayer();
      if (!player || !ready || !auto.current) {
        return;
      }

      // check if we're waiting for the interactive client
      if (
        interactive &&
        interactiveClient.handyKey &&
        currentScript !== scene.paths.funscript
      ) {
        return;
      }

      player.play();
      auto.current = false;
    }, [
      getPlayer,
      scene,
      ready,
      interactiveClient,
      currentScript,
      interactive,
    ]);

    // Attach handler for onComplete event
    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      function ended(this: VideoJsPlayer) {
        // the vendor plugin loops by watching timeupdate for currentTime
        // getting within ~1s of the end and seeking back before playback
        // actually completes - a margin that a full-video loop (nothing
        // set, so the loop point *is* the true end) can lose the race
        // against, letting "ended" fire and advance the queue instead of
        // looping. Enforce the loop directly here as a backstop.
        const opts = this.abLoopPlugin.getOptions();
        if (opts.enabled) {
          this.currentTime(typeof opts.start === "number" ? opts.start : 0);
          this.play();
          return;
        }

        onComplete();
      }

      player.on("ended", ended);

      return () => player.off("ended", ended);
    }, [getPlayer, onComplete]);

    // Try to detect that the player has passed the end point of a Marker.
    // Only playing through the end point counts: seeking more than a second
    // past it does not.
    useEffect(() => {
      const player = getPlayer();
      if (!player || !endTime) return;
      const end = endTime;
      // timeupdate fires several times a second, so only report the end once
      // until playback goes back before the end point
      let completed = false;
      function markerComplete(this: VideoJsPlayer) {
        // an AB loop goes back to its start instead of moving on
        if (this.abLoopPlugin.getOptions().enabled) return;

        const t = this.currentTime();
        if (t < end) {
          completed = false;
          return;
        }
        if (!completed && !this.paused() && t <= end + 1) {
          completed = true;
          onComplete();
        }
      }
      player.on("timeupdate", markerComplete);
      return () => {
        player.off("timeupdate", markerComplete);
      };
    }, [getPlayer, onComplete, endTime]);

    // set up mediaSession plugin
    useEffect(() => {
      const player = getPlayer();
      if (!player) return;

      // set up mediasession plugin
      // get performer names as array
      const performers = scene?.performers.map((p) => p.name).join(", ");
      player
        .mediaSession()
        .setMetadata(
          scene?.title ?? "Stash",
          scene?.studio?.name ?? performers ?? "Stash",
          scene.paths.screenshot || ""
        );
    }, [getPlayer, scene]);

    const pausedBeforeScrubber = useRef(true);

    function onScrubberScroll() {
      const player = getPlayer();
      if (started.current && player) {
        pausedBeforeScrubber.current = player.paused();
        player.pause();
      }
    }

    function onScrubberSeek(seconds: number) {
      const player = getPlayer();
      if (started.current && player) {
        player.currentTime(seconds);
        if (!pausedBeforeScrubber.current) {
          player.play();
        }
      } else {
        setTime(seconds);
      }
    }

    // Override spacebar to always pause/play
    function onKeyDown(this: HTMLDivElement, event: KeyboardEvent) {
      const player = getPlayer();
      if (!player) return;

      if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) {
        return;
      }
      if (event.key === " ") {
        event.preventDefault();
        event.stopPropagation();
        if (player.paused()) {
          player.play();
        } else {
          player.pause();
        }
      }
    }

    const isPortrait = file?.height && file?.width && file.height > file.width;

    return (
      <div
        className={cx("VideoPlayer", {
          portrait: isPortrait,
          "no-file": !file,
        })}
        onKeyDownCapture={onKeyDown}
      >
        <div className="video-wrapper" ref={videoRef} />
        {interactive &&
          (interactiveState !== ConnectionState.Ready ||
            getPlayer()?.paused()) && <SceneInteractiveStatus />}
        {file && showScrubber && (
          <ScenePlayerScrubber
            file={file}
            scene={scene}
            time={time}
            onSeek={onScrubberSeek}
            onScroll={onScrubberScroll}
          />
        )}
      </div>
    );
  }
);

export default ScenePlayer;
