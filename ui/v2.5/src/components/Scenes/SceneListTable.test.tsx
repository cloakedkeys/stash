import type { ComponentProps } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi } from "vitest";
import type { SlimSceneDataFragment } from "src/core/generated-graphql";
import type { ListTable } from "../List/ListTable";
import { SceneListTable } from "./SceneListTable";

vi.mock("react-intl", () => ({
  useIntl: () => ({ formatMessage: ({ id }: { id: string }) => id }),
}));
vi.mock("src/core/StashService", () => ({ useSceneUserDataUpdate: () => [] }));
vi.mock("src/hooks/useTableColumns", () => ({ useTableColumns: () => ({}) }));
vi.mock("src/utils/navigation", () => ({
  default: { makeGroupScenesUrl: ({ id }: { id: string }) => `/groups/${id}` },
}));
vi.mock("../Shared/Rating/RatingSystem", () => ({ RatingSystem: () => null }));
vi.mock("../List/ListTable", () => ({
  ListTable: ({
    items,
    renderCell,
  }: ComponentProps<typeof ListTable<SlimSceneDataFragment>>) =>
    renderCell({ value: "groups", label: "Groups" }, items[0], 0),
}));

it("keeps group links inline and truncates the list only once", () => {
  const scene = {
    id: "1",
    groups: ["One", "Two", "Three"].map((name) => ({
      group: { id: name, name },
    })),
  } as unknown as SlimSceneDataFragment;
  const html = renderToStaticMarkup(
    <MemoryRouter>
      <SceneListTable
        scenes={[scene]}
        selectedIds={new Set()}
        onSelectChange={() => {}}
      />
    </MemoryRouter>
  );
  expect(html).toContain("comma-list overflowable");
  expect(html.match(/<li>/g)).toHaveLength(3);
  expect(html.match(/href="\/groups\//g)).toHaveLength(3);
  expect(html).not.toContain("ellips-data");
});
