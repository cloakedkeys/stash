import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import type * as GQL from "src/core/generated-graphql";
import { SceneFileInfoPanel } from "./SceneFileInfoPanel";

const user = vi.hoisted(() => ({ canModify: true, limited: false }));

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
vi.mock("src/hooks/CurrentUser", () => ({
  useCanModify: () => user.canModify,
  useLibraryLimited: () => user.limited,
}));
vi.mock("src/hooks/Toast", () => ({ useToast: () => ({}) }));
vi.mock("./VRMetadataEditor", () => ({ VRMetadataEditor: () => null }));
vi.mock("src/components/Shared/RevealInFilesystemButton", () => ({
  RevealInFilesystemButton: () => null,
}));

function hasLink(phash = true, scene = {}) {
  const file = {
    id: "5",
    path: "/a.mp4",
    size: 1,
    duration: 1,
    fingerprints: phash ? [{ type: "phash", value: "b078df7803a56a87" }] : [],
  };
  const props = {
    id: "2",
    title: "a",
    files: [file],
    stash_ids: [],
    urls: [],
    paths: {},
    ...scene,
  } as unknown as GQL.SceneDataFragment;
  const html = renderToStaticMarkup(
    <IntlProvider locale="en" onError={() => {}}>
      <MemoryRouter>
        <SceneFileInfoPanel scene={props} />
      </MemoryRouter>
    </IntlProvider>
  );
  expect(html).toContain("/a.mp4");
  return html.includes("/sceneDuplicateChecker?scene=2");
}

beforeEach(() => {
  user.canModify = true;
  user.limited = false;
});

it("links to the duplicates of a scene with a phash", () => {
  expect(hasLink()).toBe(true);
  expect(hasLink(false)).toBe(false);
});

it("has no link for a part of a file, which isn't compared", () => {
  expect(hasLink(true, { start_time: 10, end_time: 20 })).toBe(false);
});

it("has no link for users who can't open the duplicate checker", () => {
  user.canModify = false;
  expect(hasLink()).toBe(false);
  user.canModify = true;
  user.limited = true;
  expect(hasLink()).toBe(false);
});
