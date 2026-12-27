interface INamedTag {
  name: string;
  aliases?: string[] | null;
}

function namesOf(tag: INamedTag) {
  return [tag.name, ...(tag.aliases ?? [])].map((n) => n.toLowerCase());
}

/**
 * Moves the favourite tags to the top, and otherwise keeps the order. A tag
 * with exactly the typed name stays first, because Enter picks the first one.
 */
export function favoritesFirst<T extends INamedTag & { favorite?: boolean }>(
  input: string,
  tags: T[]
): T[] {
  const typed = input.trim().toLowerCase();
  const rank = (t: T) => {
    if (typed && t.name.toLowerCase() === typed) return 0;
    return t.favorite ? 1 : 2;
  };

  return [...tags].sort((a, b) => rank(a) - rank(b));
}

/**
 * Returns true if the server may have left out the tag with exactly the typed
 * name, since it only sends the first tags in its own order.
 */
export function mayMissExactTag(input: string, tags: INamedTag[], max: number) {
  const typed = input.trim().toLowerCase();
  return (
    !!typed &&
    tags.length >= max &&
    !tags.some((t) => t.name.toLowerCase() === typed)
  );
}

/**
 * Returns true if the picker should offer to create a tag with the typed name.
 * @param known tags which were found, or which can't be chosen here
 * @param chosen tags which are in the field. These aren't listed anymore, so
 * typing the start of one and pressing Enter would create a tag by accident.
 * @param reserved a name which is about to be used by another tag
 */
export function canCreateTag(
  input: string,
  known: INamedTag[],
  chosen: INamedTag[],
  reserved?: string
) {
  const typed = input.trim().toLowerCase();
  if (!typed || typed === reserved?.trim().toLowerCase()) return false;

  return (
    !known.some((t) => namesOf(t).includes(typed)) &&
    !chosen.some((t) => namesOf(t).some((n) => n.startsWith(typed)))
  );
}
