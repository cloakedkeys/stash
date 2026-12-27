import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { ToastProvider } from "src/hooks/Toast";
import { expect, it, vi } from "vitest";
import NavUtils from "src/utils/navigation";
import { SceneDuplicateChecker } from "./SceneDuplicateChecker";

const page = vi.hoisted(() => ({ search: "", filter: undefined as unknown }));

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

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
vi.mock("react-router-dom", () => ({
  useHistory: () => ({ location: { search: page.search }, push: vi.fn() }),
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({ configuration: { interface: {} } }),
}));
vi.mock("src/core/generated-graphql", async (importOriginal) => ({
  ...(await importOriginal<typeof import("src/core/generated-graphql")>()),
  useFindDuplicateScenesQuery: (options: {
    variables: { scene_filter?: unknown };
  }) => {
    page.filter = options.variables.scene_filter;
    return {
      data: {
        findDuplicateScenes: [
          [scene("1"), scene("2")],
          [scene("3"), scene("4")],
        ],
      },
      loading: false,
      refetch: vi.fn(),
    };
  },
  useFindScenesQuery: () => ({ data: undefined }),
}));

function render(search: string) {
  page.search = search;
  return renderToStaticMarkup(
    <IntlProvider locale="en" onError={() => {}}>
      <ToastProvider>
        <SceneDuplicateChecker />
      </ToastProvider>
    </IntlProvider>
  );
}

it("only shows the duplicates of a scene", () => {
  const html = render("?scene=2");
  expect(html).toContain("Scene 1");
  expect(html).toContain("Scene 2");
  expect(html).not.toContain("Scene 3");
  expect(html).toContain("dupe_check.show_all");
  // the filter would leave out all scenes that it could be a duplicate of
  expect(page.filter).toBeUndefined();
});

it("shows all duplicates without a scene", () => {
  const html = render("");
  expect(html).toContain("Scene 1");
  expect(html).toContain("Scene 3");
  expect(html).not.toContain("dupe_check.show_all");
});

it("ignores what isn't the ID of a scene", () => {
  const html = render("?scene=%25");
  expect(html).toContain("Scene 1");
  expect(html).not.toContain("dupe_check.show_all");
});

it("links from a scene to its duplicates", () => {
  expect(NavUtils.makeSimilarScenesUrl("2")).toBe(
    "/sceneDuplicateChecker?scene=2&distance=4"
  );
});
