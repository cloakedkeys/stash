import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { ToastProvider } from "src/hooks/Toast";
import { describe, expect, it, vi } from "vitest";
import { SceneDuplicateChecker } from "./SceneDuplicateChecker";

const page = vi.hoisted(() => ({ canModify: true }));

const scene = vi.hoisted(() => (id: string) => ({
  id,
  title: `Scene ${id}`,
  paths: {},
  files: [{ id, size: 1, path: `/${id}.mp4`, video_codec: "h264" }],
  performers: [],
  tags: [],
  groups: [],
  galleries: [],
  scene_markers: [],
  stash_ids: [],
  not_duplicate_of: [],
}));

vi.mock("src/hooks/CurrentUser", () => ({
  useCanModify: () => page.canModify,
}));
vi.mock("./NotDuplicates", () => ({
  NotDuplicatesButton: () => <span data-action="not-duplicates" />,
}));
vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
vi.mock("react-router-dom", () => ({
  useHistory: () => ({ location: { search: "" }, push: vi.fn() }),
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({ configuration: { interface: {} } }),
}));
vi.mock("src/core/generated-graphql", async (importOriginal) => ({
  ...(await importOriginal<typeof import("src/core/generated-graphql")>()),
  useFindDuplicateScenesQuery: () => ({
    data: { findDuplicateScenes: [[scene("1"), scene("2")]] },
    loading: false,
    refetch: vi.fn(),
  }),
  useFindScenesQuery: () => ({ data: undefined }),
}));

function render(canModify: boolean) {
  page.canModify = canModify;
  return renderToStaticMarkup(
    <IntlProvider locale="en" onError={() => {}}>
      <ToastProvider>
        <SceneDuplicateChecker />
      </ToastProvider>
    </IntlProvider>
  );
}

const changes = [
  'data-action="delete"',
  'data-action="merge"',
  'data-action="not-duplicates"',
  'id="chkSafeSelect"',
  "dupe_check.select_options",
];

const checkboxes = (html: string) => html.split('type="checkbox"').length - 1;

describe("scene duplicate checker actions", () => {
  it("are shown to users who can change the library", () => {
    const html = render(true);
    for (const change of changes) expect(html).toContain(change);
  });

  // the server refuses them, so a viewer only sees the duplicates
  it("are hidden from viewers", () => {
    const html = render(false);
    expect(html).toContain("Scene 1");
    expect(html).toContain("Scene 2");
    for (const change of changes) expect(html).not.toContain(change);
    // nothing to tick: the search options keep theirs, the two scenes have none
    expect(checkboxes(html)).toBe(checkboxes(render(true)) - 3);
  });
});
