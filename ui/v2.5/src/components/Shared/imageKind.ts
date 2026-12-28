// The kind of a picture, such as "face", as the server stores it: trimmed and
// lower case, at most 32 letters, digits, spaces, "-" or "_". Empty means none.
export const maxImageKindLength = 32;

export const performerImageKinds = ["face", "front", "back", "full body"];
export const studioImageKinds = ["icon", "banner", "wordmark"];

// Returns the kind to store, "" for none, or undefined if it isn't allowed.
export function normalizeImageKind(kind: string): string | undefined {
  const ret = kind.trim().toLowerCase();
  if ([...ret].length > maxImageKindLength) return undefined;
  if (!/^[\p{L}\p{Nd} _-]*$/u.test(ret)) return undefined;
  return ret;
}

// The suggestions for a kind box: the usual ones, then the others in use.
export function imageKindSuggestions(usual: string[], inUse: string[] = []) {
  return [...new Set([...usual, ...inUse])];
}
