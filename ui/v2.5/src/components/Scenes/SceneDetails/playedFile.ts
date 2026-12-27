import { useMemo, useState } from "react";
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

/** Lets the user play another file of the scene, without changing the scene. */
export function usePlayedFile(scene: GQL.SceneDataFragment | undefined) {
  const [chosen, setChosen] = useState<{
    sceneID: string;
    fileID: string;
    time: number;
  }>();

  const primaryID = scene?.files[0]?.id;
  // another scene, or the file isn't there anymore
  const isValid =
    chosen?.sceneID === scene?.id &&
    !!scene?.files.some((f) => f.id === chosen?.fileID);
  const playedFileID = isValid ? chosen!.fileID : primaryID;
  const isOther = playedFileID !== primaryID;

  const { data } = GQL.useSceneFileStreamsQuery({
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

  function playFile(fileID: string) {
    if (!scene) return;
    setChosen({ sceneID: scene.id, fileID, time: getPlayerPosition() ?? 0 });
  }

  return {
    playerScene,
    playedFileID,
    playFile,
    /** where to go on after changing the file, if it was changed */
    startTime: isValid ? chosen!.time : undefined,
  };
}
