export const languageMap = new Map<string, string>([
  ["de", "Deutsch"],
  ["en", "English"],
  ["es", "Español"],
  ["fr", "Français"],
  ["it", "Italiano"],
  ["ja", "日本語"],
  ["ko", "한국어"],
  ["nl", "Nederlands"],
  ["pt", "Português"],
  ["ru", "Русский"],
  ["00", "Unknown"], // stash reserved language code
]);

// Names shown before they were corrected. Saved filters store the shown name,
// so these still have to find their language.
const oldLanguageNames = new Map<string, string>([
  ["Deutsche", "de"],
  ["日本", "ja"],
  ["한국인", "ko"],
  ["Holandés", "nl"],
]);

// Turns a caption's language code into its standard short form, so that
// three-letter codes such as "jpn" or "ger" become "ja" or "de".
// Returns the code unchanged if it isn't a valid language code.
export const canonicalLanguageCode = (code: string) => {
  try {
    return Intl.getCanonicalLocales(code)[0] ?? code;
  } catch {
    return code;
  }
};

const capitalise = (s: string, locale: string) =>
  s.charAt(0).toLocaleUpperCase(locale) + s.slice(1);

// The name to show for a caption's language code, in that language.
// Falls back to the code itself when the language isn't known.
export const languageName = (code: string) => {
  const known = languageMap.get(code);
  if (known) {
    return known;
  }

  if (code.toLowerCase() === "und") {
    return languageMap.get("00")!;
  }

  const canonical = canonicalLanguageCode(code);
  const mapped = languageMap.get(canonical);
  if (mapped) {
    return mapped;
  }

  try {
    const name = new Intl.DisplayNames([canonical], {
      type: "language",
      fallback: "none",
    }).of(canonical);
    if (name) {
      return capitalise(name, canonical);
    }
  } catch {
    // not a language code the browser knows
  }

  return code;
};

// the two-letter language codes (ISO 639-1), without old ones for another code
const languageCodes = (
  "aa ab ae af ak am an ar as av ay az ba be bg bh bi bm bn bo br bs ca " +
  "ce ch co cr cs cu cv cy da de dv dz ee el en eo es et eu fa ff fi fj " +
  "fo fr fy ga gd gl gn gu gv ha he hi ho hr ht hu hy hz ia id ie ig ii " +
  "ik io is it iu ja jv ka kg ki kj kk kl km kn ko kr ks ku kv kw ky la " +
  "lb lg li ln lo lt lu lv mg mh mi mk ml mn mr ms mt my na nb nd ne ng " +
  "nl nn no nr nv ny oc oj om or os pa pi pl ps pt qu rm rn ro ru rw sa " +
  "sc sd se sg si sk sl sm sn so sq sr ss st su sv sw ta te tg th ti tk tl " +
  "tn to tr ts tt tw ty ug uk ur uz ve vi vo wa wo xh yi yo za zh zu"
).split(" ");

let languages: Map<string, string> | undefined;

// All languages with a two-letter code, by their code. The names are sorted,
// with unknown as the last one. Browsers don't know the names of the same
// languages, so one without a name is listed by its code.
export const allLanguages = () => {
  if (languages) return languages;

  const ret = new Map(languageMap);
  const names = new Set(ret.values());
  for (const code of languageCodes) {
    if (ret.has(code)) continue;
    const name = languageName(code);
    // some browsers have one name for two languages
    const unique = names.has(name) ? code : name;
    names.add(unique);
    ret.set(code, unique);
  }

  const unknown = "00";
  languages = new Map(
    [...ret].sort(([a, aName], [b, bName]) => {
      if (a === unknown || b === unknown) return a === unknown ? 1 : -1;
      return aName.localeCompare(bName);
    })
  );
  return languages;
};

// Returns the name to show for a saved value: the current name for an old one,
// and the name of a language that was saved by its code. Anything else is
// returned unchanged.
export const currentLanguageName = (value: string) => {
  const code = oldLanguageNames.get(value) ?? value;
  return allLanguages().get(code) ?? value;
};

// Returns the value to save for a shown name. The languages in languageMap have
// always been saved by name. The others are saved by their code, because their
// names come from the browser and can differ between browsers.
export const languageToSave = (name: string) => {
  for (const known of languageMap.values()) {
    if (known === name) return name;
  }
  return valueToCode(name) ?? name;
};

// The code of a language and its name in the user's language, so that both
// "cs" and "Czech" find "Čeština".
export const languageSearchText = (name: string, locale: string) => {
  const code = valueToCode(name) ?? "";
  try {
    const translated = new Intl.DisplayNames([locale], { type: "language" });
    return `${code} ${translated.of(code)}`;
  } catch {
    return code;
  }
};

// Converts a Captions filter value (a language name) to the code sent to the
// server. A value that isn't a known name, for example one typed into a link,
// is sent as it is rather than as an empty code.
export const valueToCode = (value?: string | null) => {
  if (!value) {
    return undefined;
  }

  const known = [...allLanguages()].find(([, name]) => name === value);
  return known?.[0] ?? oldLanguageNames.get(value) ?? value;
};

/** The value of the caption language setting which turns captions off */
export const captionsOff = "off";

/**
 * The language of the captions to turn on when a scene opens, or undefined for
 * none.
 * @param setting a language code, captionsOff, or empty for the browser's
 */
export const getDefaultCaptionLanguage = (
  setting: string | undefined,
  browserLanguage: string
) => {
  if (setting === captionsOff) return undefined;
  return canonicalLanguageCode(setting || browserLanguage.split(/[-_]/)[0]);
};

/** Returns true if the user has saved a style in the player's own dialog. */
export const hasSavedCaptionStyle = () => {
  try {
    // the key that Video.js uses
    return localStorage.getItem("vjs-text-track-settings") !== null;
  } catch {
    // storage is blocked
    return false;
  }
};

// ass and ssa files lose their styles, so any other kind is better
const captionTypes = ["vtt", "srt", "ass", "ssa"];

// Sorts captions by how well the player supports their kind of file.
export const sortCaptions = <T extends { caption_type: string }>(
  captions: T[]
) => {
  const rank = ({ caption_type }: T) => {
    const i = captionTypes.indexOf(caption_type.toLowerCase());
    return i === -1 ? captionTypes.length : i;
  };
  return [...captions].sort((a, b) => rank(a) - rank(b));
};
