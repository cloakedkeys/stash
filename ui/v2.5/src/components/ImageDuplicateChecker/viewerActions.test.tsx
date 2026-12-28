import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { ToastProvider } from "src/hooks/Toast";
import { describe, expect, it, vi } from "vitest";
import ImageDuplicateChecker from "./ImageDuplicateChecker";

const page = vi.hoisted(() => ({ canModify: true }));

const image = (id: string) => ({
  id,
  title: `Image ${id}`,
  paths: { thumbnail: "" },
  visual_files: [{ id, path: `/${id}.jpg`, size: 1, width: 1, height: 1 }],
});

vi.mock("src/hooks/CurrentUser", () => ({
  useCanModify: () => page.canModify,
}));
vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
vi.mock("react-router-dom", () => ({
  Link: ({ to, children }: { to: string; children: ReactNode }) => (
    <a href={to}>{children}</a>
  ),
}));
vi.mock("src/core/generated-graphql", async (importOriginal) => ({
  ...(await importOriginal<typeof import("src/core/generated-graphql")>()),
  useFindDuplicateImagesQuery: () => ({
    data: { findDuplicateImages: [[image("1"), image("2")]] },
    loading: false,
    refetch: vi.fn(),
  }),
}));

function render(canModify: boolean) {
  page.canModify = canModify;
  return renderToStaticMarkup(
    <IntlProvider locale="en" onError={() => {}}>
      <ToastProvider>
        <ImageDuplicateChecker />
      </ToastProvider>
    </IntlProvider>
  );
}

const changes = [
  "actions.delete",
  'data-action="merge"',
  "image_dupe_check.merge_page",
  "dupe_check.select_options",
  'type="checkbox"',
];

describe("image duplicate checker actions", () => {
  it("are shown to users who can change the library", () => {
    const html = render(true);
    for (const change of changes) expect(html).toContain(change);
  });

  // the server refuses them, so a viewer only sees the duplicates
  it("are hidden from viewers", () => {
    const html = render(false);
    expect(html).toContain("Image 1");
    expect(html).toContain("Image 2");
    for (const change of changes) expect(html).not.toContain(change);
  });
});
