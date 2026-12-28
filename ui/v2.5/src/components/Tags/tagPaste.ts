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

/**
 * Splits the names that weren't found into those that can be created and the
 * one that can't: the name of the tag being edited, which would then be taken.
 */
export function namesToCreate(missing: string[], reserved?: string) {
  const own = reserved?.trim().toLowerCase();
  const create = missing.filter((n) => n.toLowerCase() !== own);
  const skipped = missing.filter((n) => n.toLowerCase() === own);
  return { create, skipped };
}
