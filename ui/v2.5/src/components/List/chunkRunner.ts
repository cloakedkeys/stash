import { ApolloError } from "@apollo/client";

/** Items an edit sends at once. One part is one transaction on the server. */
export const EDIT_CHUNK_SIZE = 500;
/** Items a delete sends at once. */
export const DELETE_CHUNK_SIZE = 100;

// Items that failed alone in a row, with none applied in between, after which
// the run ends: the error is then most likely not about the items.
const MAX_FAILURES_IN_A_ROW = 5;

export interface IFailedItem {
  id: string;
  error: string;
}

export interface IChunkResult {
  total: number;
  applied: number;
  /** ids of the items that no longer exist */
  missing: string[];
  failed: IFailedItem[];
  /** whether the run ended before every item was done */
  stopped: boolean;
  /** the error that ended the run, if one did */
  error?: string;
  /**
   * The server didn't answer for this many items, the last ones sent. They
   * may have been changed or not.
   */
  unanswered?: number;
}

export function errorMessage(e: unknown) {
  return e instanceof Error ? e.message : String(e);
}

/**
 * Whether the server refused the request. Otherwise it may not have got it at
 * all, and a smaller part would fail the same way.
 */
function wasRefused(e: unknown) {
  return !(e instanceof ApolloError) || e.graphQLErrors.length > 0;
}

/**
 * Whether the error says that an item no longer exists, as the bulk mutations
 * do: "scene with id 12 not found".
 */
export function notFound(typeName: string) {
  return (id: string, e: unknown) =>
    errorMessage(e).includes(`${typeName} with id ${id} not found`);
}

/**
 * Sends the ids a part at a time, one after another. A part that fails is
 * split in half and tried again, until the item that fails is alone; that
 * item is skipped and the run goes on. Parts already applied stay applied when
 * the run is stopped.
 */
export async function runInChunks(
  ids: string[],
  apply: (ids: string[]) => Promise<unknown>,
  options: {
    chunkSize: number;
    /** called with the number of items done, after each request */
    onProgress?: (done: number) => void;
    /** asked before each request */
    isStopped?: () => boolean;
    isMissing?: (id: string, e: unknown) => boolean;
  }
): Promise<IChunkResult> {
  const { chunkSize, onProgress, isStopped, isMissing } = options;
  const result: IChunkResult = {
    total: ids.length,
    applied: 0,
    missing: [],
    failed: [],
    stopped: false,
  };

  const parts: string[][] = [];
  for (let i = 0; i < ids.length; i += chunkSize) {
    parts.push(ids.slice(i, i + chunkSize));
  }

  let done = 0;
  let failuresInARow = 0;
  while (parts.length > 0) {
    if (isStopped?.()) {
      result.stopped = true;
      break;
    }

    const part = parts.shift()!;
    try {
      await apply(part);
      result.applied += part.length;
      failuresInARow = 0;
    } catch (e) {
      if (!wasRefused(e)) {
        result.stopped = true;
        result.error = errorMessage(e);
        result.unanswered = part.length;
        break;
      }

      if (part.length > 1) {
        const half = Math.ceil(part.length / 2);
        parts.unshift(part.slice(0, half), part.slice(half));
        continue;
      }

      const [id] = part;
      if (isMissing?.(id, e)) {
        result.missing.push(id);
      } else {
        result.failed.push({ id, error: errorMessage(e) });
        failuresInARow++;
        if (failuresInARow >= MAX_FAILURES_IN_A_ROW && parts.length > 0) {
          result.stopped = true;
          result.error = errorMessage(e);
        }
      }
    }

    done += part.length;
    onProgress?.(done);
    if (result.stopped) break;
  }

  return result;
}
