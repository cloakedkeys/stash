/**
 * The AB loop to start when a marker is opened, or undefined if it should just
 * play. It needs the AB loop controls, because they're the way to stop it.
 */
export function getMarkerLoop(
  start: number | undefined,
  end: number | null | undefined,
  ui: { loopMarkers?: boolean; showAbLoopControls?: boolean } | undefined
) {
  if (!ui?.loopMarkers || !ui.showAbLoopControls) return undefined;
  if (start === undefined || end == null || end <= start) return undefined;

  return { start, end, enabled: true };
}
