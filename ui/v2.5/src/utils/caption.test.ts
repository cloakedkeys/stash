import { describe, expect, it, vi } from "vitest";
import { CriterionModifier } from "src/core/generated-graphql";
import { CaptionCriterion } from "src/models/list-filter/criteria/captions";
import {
  allLanguages,
  canonicalLanguageCode,
  captionsOff,
  currentLanguageName,
  getDefaultCaptionLanguage,
  languageMap,
  languageName,
  sortCaptions,
  languageSearchText,
  valueToCode,
} from "./caption";

describe("caption language names", () => {
  it("names each language in that language", () => {
    expect(languageMap.get("de")).toBe("Deutsch");
    expect(languageMap.get("ja")).toBe("日本語");
    expect(languageMap.get("ko")).toBe("한국어");
    expect(languageMap.get("nl")).toBe("Nederlands");
  });

  it("finds the code for every shown name", () => {
    for (const [code, name] of languageMap) {
      expect(valueToCode(name)).toBe(code);
    }
  });

  it("still reads filters saved with the old names", () => {
    expect(valueToCode("Deutsche")).toBe("de");
    expect(valueToCode("日本")).toBe("ja");
    expect(valueToCode("한국인")).toBe("ko");
    expect(valueToCode("Holandés")).toBe("nl");
  });

  it("loads old names in saved and linked filters as the current name", () => {
    const saved = new CaptionCriterion();
    saved.setFromSavedCriterion({
      modifier: CriterionModifier.Includes,
      value: "Holandés",
    });
    expect(saved.value).toBe("Nederlands");
    expect(saved.toCriterionInput().value).toBe("nl");

    const linked = new CaptionCriterion();
    linked.fromDecodedParams({
      modifier: CriterionModifier.Excludes,
      value: "日本",
    });
    expect(linked.value).toBe("日本語");
    expect(linked.toCriterionInput().value).toBe("ja");

    expect(currentLanguageName("English")).toBe("English");
    expect(currentLanguageName("Klingon")).toBe("Klingon");
  });

  it("returns nothing for empty names", () => {
    expect(valueToCode("")).toBeUndefined();
    expect(valueToCode(null)).toBeUndefined();
  });

  it("sends an unknown name as it is instead of an empty code", () => {
    expect(valueToCode("Klingon")).toBe("Klingon");
    expect(valueToCode("jpn")).toBe("jpn");
  });
});

describe("caption language codes", () => {
  it("names two-letter codes from the list", () => {
    expect(languageName("ja")).toBe("日本語");
    expect(languageName("nl")).toBe("Nederlands");
    expect(languageName("00")).toBe("Unknown");
  });

  it("names three-letter codes", () => {
    expect(languageName("jpn")).toBe("日本語");
    expect(languageName("eng")).toBe("English");
    expect(languageName("ger")).toBe("Deutsch");
    expect(languageName("deu")).toBe("Deutsch");
    expect(languageName("dut")).toBe("Nederlands");
    expect(languageName("fre")).toBe("Français");
  });

  it("names languages missing from the list", () => {
    expect(languageName("zh")).toBe("中文");
    expect(languageName("chi")).toBe("中文");
    expect(languageName("pt-BR")).toBe("Português (Brasil)");
  });

  it("names the undetermined code as unknown", () => {
    expect(languageName("und")).toBe("Unknown");
  });

  it("falls back to the code itself", () => {
    expect(languageName("xyz")).toBe("xyz");
    expect(languageName("not a code")).toBe("not a code");
    expect(languageName("")).toBe("");
  });

  it("turns three-letter codes into the short form", () => {
    expect(canonicalLanguageCode("jpn")).toBe("ja");
    expect(canonicalLanguageCode("ger")).toBe("de");
    expect(canonicalLanguageCode("en")).toBe("en");
    expect(canonicalLanguageCode("not a code")).toBe("not a code");
  });
});

it("prefers captions the player supports best", () => {
  const types = ["ass", "srt", "SSA", "vtt", "ass"];
  const sorted = sortCaptions(types.map((caption_type) => ({ caption_type })));
  expect(sorted.map((c) => c.caption_type)).toEqual([
    "vtt",
    "srt",
    "ass",
    "ass",
    "SSA",
  ]);
});

describe("all languages", () => {
  const names = [...allLanguages().values()];

  it("has every language once, with unknown at the end", () => {
    expect(names).toContain("Čeština");
    expect(names).toContain("Polski");
    expect(names).toContain("Deutsch");
    expect(new Set(names).size).toBe(names.length);
    expect(names.length).toBe(185);
    expect(allLanguages().get("tl")).toBe("Filipino");
    expect(names.at(-1)).toBe("Unknown");
  });

  it("lists a language by its code if the browser has no name for it", async () => {
    vi.resetModules();
    const { of } = Intl.DisplayNames.prototype;
    vi.spyOn(Intl.DisplayNames.prototype, "of").mockImplementation(function (
      this: Intl.DisplayNames,
      code
    ) {
      return code === "cs" ? undefined : of.call(this, code);
    });
    const fresh = await import("./caption");
    expect(fresh.allLanguages().get("cs")).toBe("cs");
    expect(fresh.allLanguages().get("pl")).toBe("Polski");
    expect(fresh.valueToCode("cs")).toBe("cs");
    vi.restoreAllMocks();
  });

  it("finds the code for every name", () => {
    for (const [code, name] of allLanguages()) {
      expect(valueToCode(name)).toBe(code);
    }
  });

  function save(name: string) {
    const c = new CaptionCriterion();
    c.value = name;
    const saved: { captions?: { value: string } } = {};
    c.applyToSavedCriterion(saved);
    return { saved: saved.captions!, query: c.toQueryParams() };
  }

  it("saves the languages from before by name, and the others by code", () => {
    expect(save("Nederlands").saved.value).toBe("Nederlands");
    expect(save("Nederlands").query.value).toBe("Nederlands");
    expect(save("Čeština").saved.value).toBe("cs");
    expect(save("Čeština").query.value).toBe("cs");
  });

  it("is found by its code and its name in the user's language", () => {
    expect(languageSearchText("Čeština", "en-GB")).toBe("cs Czech");
    expect(languageSearchText("Čeština", "de-DE")).toBe("cs Tschechisch");
    expect(languageSearchText("Unknown", "en-GB")).toBe("00");
  });

  it("shows the name of a language saved by code", () => {
    const loaded = new CaptionCriterion();
    loaded.setFromSavedCriterion({
      modifier: CriterionModifier.Includes,
      value: "cs",
    });
    expect(loaded.value).toBe("Čeština");
    expect(loaded.toCriterionInput().value).toBe("cs");

    const linked = new CaptionCriterion();
    linked.fromDecodedParams({ value: "cs" });
    expect(linked.value).toBe("Čeština");
  });
});

describe("getDefaultCaptionLanguage", () => {
  it("is the browser's language unless one is chosen", () => {
    expect(getDefaultCaptionLanguage(undefined, "en-GB")).toBe("en");
    expect(getDefaultCaptionLanguage("", "de")).toBe("de");
    expect(getDefaultCaptionLanguage("", "pt_BR")).toBe("pt");
  });

  it("is the language from the settings", () => {
    expect(getDefaultCaptionLanguage("cs", "en-GB")).toBe("cs");
    expect(getDefaultCaptionLanguage("jpn", "en-GB")).toBe("ja");
  });

  it("is nothing if captions are off", () => {
    expect(getDefaultCaptionLanguage(captionsOff, "en-GB")).toBeUndefined();
  });
});
