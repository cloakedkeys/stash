import type { ComponentProps } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi } from "vitest";
import type {
  SlimAudioDataFragment,
  SlimGalleryDataFragment,
  SlimSceneDataFragment,
} from "src/core/generated-graphql";
import { AudioListTable } from "../Audios/AudioListTable";
import { GalleryListTable } from "../Galleries/GalleryListTable";
import type { ListTable } from "../List/ListTable";
import { SceneListTable } from "./SceneListTable";

vi.mock("react-intl", () => ({
  useIntl: () => ({ formatMessage: ({ id }: { id: string }) => id }),
}));
vi.mock("src/core/StashService", () => ({
  useAudioUserDataUpdate: () => [],
  useGalleryUserDataUpdate: () => [],
  useSceneUserDataUpdate: () => [],
}));
vi.mock("src/hooks/useTableColumns", () => ({ useTableColumns: () => ({}) }));
vi.mock("src/utils/navigation", () => ({
  default: {
    makeGroupScenesUrl: ({ id }: { id: string }) => `/groups/${id}`,
    makeGroupAudiosUrl: ({ id }: { id: string }) => `/groups/${id}`,
  },
}));
vi.mock("../Shared/Rating/RatingSystem", () => ({ RatingSystem: () => null }));
vi.mock("../List/ListTable", () => ({
  ListTable: ({
    className,
    items,
    renderCell,
  }: ComponentProps<typeof ListTable>) => {
    const value = className === "gallery-table" ? "scenes" : "groups";
    return renderCell({ value, label: value }, items[0], 0);
  },
}));

const names = ["One", "Two", "Three"];
const props = { selectedIds: new Set<string>(), onSelectChange: () => {} };
const withGroups = {
  id: "1",
  groups: names.map((name) => ({ group: { id: name, name } })),
};
const gallery = {
  id: "1",
  scenes: names.map((title) => ({ id: title, title })),
};

it.each([
  [
    "scene groups",
    <SceneListTable
      key="scene"
      {...props}
      scenes={[withGroups as unknown as SlimSceneDataFragment]}
    />,
    "groups",
  ],
  [
    "audio groups",
    <AudioListTable
      key="audio"
      {...props}
      audios={[withGroups as unknown as SlimAudioDataFragment]}
    />,
    "groups",
  ],
  [
    "gallery scenes",
    <GalleryListTable
      key="gallery"
      {...props}
      galleries={[gallery as unknown as SlimGalleryDataFragment]}
    />,
    "scenes",
  ],
] as const)("keeps %s inline and truncates the list only once", (_, table, link) => {
  const html = renderToStaticMarkup(<MemoryRouter>{table}</MemoryRouter>);
  expect(html).toContain("comma-list overflowable");
  expect(html.match(/<li>/g)).toHaveLength(3);
  for (const name of names) {
    expect(html).toContain(`href="/${link}/${name}"`);
    expect(html).toContain(`>${name}<`);
  }
  expect(html).not.toContain("ellips-data");
});
