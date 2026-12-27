export interface IPluginError {
  /** the ID of the plugin, or undefined if it can't be told */
  plugin?: string;
  /** the component or function that it patches */
  target: string;
  error: unknown;
}

type Listener = (error: IPluginError) => void;

const reported = new Set<string>();
const waiting: IPluginError[] = [];
let listener: Listener | undefined;

// The ID of the plugin whose script is running, from the address of the script.
export function getCallingPlugin(): string | undefined {
  const current =
    typeof document !== "undefined" &&
    document.currentScript instanceof HTMLScriptElement
      ? document.currentScript.src
      : "";
  // there's no current script in events or after waiting for something
  const from = `${current}\n${new Error().stack ?? ""}`;
  const match = from.match(/\/plugin\/([^/?#\s]+)\/(?:javascript|assets)\b/);
  return match ? decodeURIComponent(match[1]) : undefined;
}

/** Reports an error of a plugin, but only the first one for each target. */
export function reportPluginError(e: IPluginError) {
  const key = `${e.plugin ?? ""}\n${e.target}`;
  if (reported.has(key)) return;
  reported.add(key);

  console.error(
    `Error in plugin ${e.plugin ?? "(unknown)"}, which patches ${e.target}. It was skipped.`,
    e.error
  );
  if (listener) {
    listener(e);
  } else {
    waiting.push(e);
  }
}

/** Sets what shows the errors to the user, including those from before. */
export function onPluginError(fn: Listener) {
  listener = fn;
  waiting.splice(0).forEach(fn);
  return () => {
    if (listener === fn) listener = undefined;
  };
}
