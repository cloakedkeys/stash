/** A part of a video that's played as a preview */
export interface IPreviewRange {
  src: string;
  start: number;
  end: number;
}

interface IMarker {
  seconds: number;
  end_seconds?: number | null;
  scene: {
    start_time?: number | null;
    end_time?: number | null;
    paths?: { stream?: string | null };
  };
}

// the length of generated previews, for markers without an end time
const defaultSeconds = 20;

/**
 * The part of the scene to play if a marker has no generated preview. The
 * browser gets the file as it is, so it doesn't cost the server anything.
 */
export function markerPreviewRange(marker: IMarker): IPreviewRange | undefined {
  const { scene, seconds: start, end_seconds: end } = marker;
  const src = scene.paths?.stream;
  if (!src) return undefined;
  // a scene that's a part of a file has to be converted to be played
  if (scene.start_time != null || scene.end_time != null) return undefined;

  return { src, start, end: end && end > start ? end : start + defaultSeconds };
}

/** Where to go on if the video has left the range, otherwise undefined. */
export function restartTime(
  { start, end }: IPreviewRange,
  { currentTime }: { currentTime: number }
) {
  // browsers don't always start exactly at the time
  const margin = 1;
  return currentTime >= end || currentTime < start - margin ? start : undefined;
}
