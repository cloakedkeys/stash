import { describe, expect, it } from "vitest";
import { createIntl } from "react-intl";
import { print } from "graphql";
import { SlimSceneDataFragmentDoc } from "src/core/generated-graphql";
import NavUtils, { handleUnsavedChanges } from "./navigation";

const intl = createIntl({
  locale: "en",
  messages: { "dialogs.unsaved_changes": "Unsaved changes" },
});

describe.each([
  ["performers", "/performers/1/scenes"],
  ["performers", "/performers/1/images/"],
  ["groups", "/groups/1/scenes"],
  ["groups", "/groups/1/scenes/"],
  ["galleries", "/galleries/1/add"],
  ["studios", "/studios/1"],
  ["tags", "/tags/1"],
])("unsaved %s editor at %s", (basepath, currentPath) => {
  it("allows viewer history on the same pathname", () => {
    const prompt = handleUnsavedChanges(intl, basepath, "1", currentPath);
    const destination = {
      pathname: currentPath,
      search: "?sortby=name",
      hash: "#image",
    };
    expect(prompt(destination)).toBe(true);
  });

  it("warns when leaving the current pathname", () => {
    const prompt = handleUnsavedChanges(intl, basepath, "1", currentPath);
    for (const pathname of [
      "/" + basepath + "/2",
      "/" + basepath + "/2/scenes",
      "/" + basepath + "/1/another-tab",
      "/" + basepath,
      "/scenes",
    ]) {
      expect(prompt({ pathname })).toBe("Unsaved changes");
    }
  });
});

it("keeps the gallery Add entity-root exception from #2291", () => {
  const prompt = handleUnsavedChanges(
    intl,
    "galleries",
    "1",
    "/galleries/1/add"
  );
  expect(prompt({ pathname: "/galleries/1" })).toBe(true);
  expect(prompt({ pathname: "/galleries/2" })).toBe("Unsaved changes");
});

it("allows the same pathname on a new performer form but warns when leaving", () => {
  const prompt = handleUnsavedChanges(
    intl,
    "performers",
    undefined,
    "/performers/new"
  );
  expect(prompt({ pathname: "/performers/new" })).toBe(true);
  for (const pathname of [
    "/performers/undefined",
    "/performers/1",
    "/performers",
  ]) {
    expect(prompt({ pathname })).toBe("Unsaved changes");
  }
});

// The edit panels for these pass handleUnsavedChanges straight to the Prompt.
// A new item that hasn't been saved has no id, so moving to an existing one in
// the same section asks too (#1899). The move to a new item once it's created
// doesn't ask because the form isn't shown while the save runs.
describe.each(["groups", "studios", "tags"])("%s", (base) => {
  it("asks when leaving a new, unsaved item for an existing one", () => {
    const prompt = handleUnsavedChanges(intl, base, undefined, `/${base}/new`);
    expect(prompt({ pathname: `/${base}/2` })).toBe("Unsaved changes");
  });

  it("asks when leaving an existing item for another", () => {
    const prompt = handleUnsavedChanges(intl, base, "1", `/${base}/1`);
    expect(prompt({ pathname: `/${base}/2` })).toBe("Unsaved changes");
  });
});

it("links to a marker with its end time if it has one", () => {
  const marker = { id: "7", seconds: 12.5, scene: { id: "3" } };
  expect(NavUtils.makeSceneMarkerUrl(marker)).toBe("/scenes/3?t=12.5");
  expect(NavUtils.makeSceneMarkerUrl({ ...marker, end_seconds: null })).toBe(
    "/scenes/3?t=12.5"
  );
  expect(NavUtils.makeSceneMarkerUrl({ ...marker, end_seconds: 20 })).toBe(
    "/scenes/3?t=12.5,20"
  );
});

it("gets the end time of the markers on scene cards", () => {
  const doc = print(SlimSceneDataFragmentDoc);
  const markers = doc.slice(doc.indexOf("scene_markers {"));
  expect(markers.slice(0, markers.indexOf("primary_tag"))).toContain(
    "end_seconds"
  );
});
