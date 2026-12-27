/**
 * Splits pasted text into tag names at commas, semicolons and new lines.
 * Returns undefined if it isn't a list, so it's pasted as usual.
 */
export function splitPastedTags(text: string): string[] | undefined {
  const names = new Map<string, string>();
  for (const part of text.split(/[,;\r\n]+/)) {
    const name = part.trim();
    if (name && !names.has(name.toLowerCase())) {
      names.set(name.toLowerCase(), name);
    }
  }

  return names.size > 1 ? [...names.values()] : undefined;
}
