import { useMemo, useRef, useState } from "react";
import * as GQL from "src/core/generated-graphql";
import { getPlayerPosition } from "src/components/ScenePlayer/util";

type Streams = GQL.SceneDataFragment["sceneStreams"];

/**
 * The scene as the player needs it to play one of its other files. Sprites and
 * captions are of the primary file, so they're left out.
 */
export function sceneWithFile(
  scene: GQL.SceneDataFragment,
  fileID: string,
  sceneStreams: Streams
): GQL.SceneDataFragment {
  const file = scene.files.find((f) => f.id === fileID);
  if (!file) return scene;

  // the player asks this one whether the file is still there
  const { stream } = scene.paths;
  const fileStream =
    stream && `${stream}${stream.includes("?") ? "&" : "?"}file_id=${fileID}`;

  return {
    ...scene,
    files: [file, ...scene.files.filter((f) => f !== file)],
    sceneStreams,
    captions: [],
    paths: {
      ...scene.paths,
      stream: fileStream,
      vtt: null,
      sprite: null,
      caption: null,
    },
  };
}

interface IChoice {
  sceneID: string;
  fileID: string;
  time: number;
}

/** What the player is given: the scene to play and where to start it. */
export interface IShownFile {
  sceneID?: string;
  playerScene?: GQL.SceneDataFragment;
  startTime?: number;
  choice?: IChoice;
}

/**
 * What the player gets next. While the streams of a newly chosen file load, it
 * keeps what it plays, rather than loading the main file in between. The time
 * of a choice is used once, when the chosen file is loaded: if the scene is
 * loaded again later, the player starts as it would without a choice.
 */
export function nextShownFile(
  prev: IShownFile | undefined,
  next: {
    scene?: GQL.SceneDataFragment;
    playerScene?: GQL.SceneDataFragment;
    // the streams of the chosen file are there
    ready: boolean;
    choice?: IChoice;
  }
): IShownFile {
  const sceneID = next.scene?.id;
  if (prev && prev.sceneID === sceneID) {
    if (!next.ready) return prev;
    if (prev.playerScene === next.playerScene && prev.choice === next.choice) {
      return prev;
    }
  }

  const isNewChoice = next.choice !== prev?.choice;
  return {
    sceneID,
    playerScene: next.playerScene,
    startTime: isNewChoice ? next.choice?.time : undefined,
    choice: next.choice,
  };
}

/** Lets the user play another file of the scene, without changing the scene. */
export function usePlayedFile(scene: GQL.SceneDataFragment | undefined) {
  const [chosen, setChosen] = useState<IChoice>();

  const primaryID = scene?.files[0]?.id;
  // another scene, or the file isn't there anymore
  const isValid =
    chosen?.sceneID === scene?.id &&
    !!scene?.files.some((f) => f.id === chosen?.fileID);
  const playedFileID = isValid ? chosen!.fileID : primaryID;
  const isOther = playedFileID !== primaryID;

  const { data, error } = GQL.useSceneFileStreamsQuery({
    skip: !isOther,
    variables: { id: scene?.id ?? "", file_id: playedFileID ?? "" },
  });

  const playerScene = useMemo(
    () =>
      scene && isOther && playedFileID && data
        ? sceneWithFile(scene, playedFileID, data.sceneStreams)
        : scene,
    [scene, isOther, playedFileID, data]
  );

  const shown = useRef<IShownFile>();
  shown.current = nextShownFile(shown.current, {
    scene,
    playerScene,
    // if the streams can't be loaded, the main file plays, as before
    ready: !isOther || !!data || !!error,
    choice: isValid ? chosen : undefined,
  });

  function playFile(fileID: string) {
    if (!scene) return;
    setChosen({ sceneID: scene.id, fileID, time: getPlayerPosition() ?? 0 });
  }

  return {
    playerScene: shown.current.playerScene,
    playedFileID,
    playFile,
    /** where to go on after changing the file, if it was just changed */
    startTime: shown.current.startTime,
  };
}
