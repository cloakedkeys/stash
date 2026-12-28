import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import messages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";
import { TagCard } from "./TagCard";
import { TagListTable } from "./TagListTable";

vi.mock("src/core/StashService", () => ({
  useTagUserDataUpdate: () => [vi.fn()],
  useConfigureUISetting: () => [vi.fn()],
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({ configuration: { ui: {} } }),
}));
vi.mock("src/hooks/useTableColumns", () => ({
  useTableColumns: (_name: string, defaultColumns: string[]) => ({
    selectedColumns: defaultColumns,
    saveColumns: vi.fn(),
  }),
}));
vi.mock("../Shared/PopoverCountButton", () => ({
  PopoverCountButton: () => null,
}));
vi.mock("../Shared/GridCard/GridCard", () => ({
  GridCard: ({
    title,
    details,
    popovers,
  }: {
    title: React.ReactNode;
    details: React.ReactNode;
    popovers: React.ReactNode;
  }) => (
    <div className="mock-grid-card">
      <div className="title">{title}</div>
      <div className="details">{details}</div>
      <div className="popovers">{popovers}</div>
    </div>
  ),
}));

function makeTag(
  id: string,
  name: string,
  hideFromPickers: boolean
): GQL.TagListDataFragment {
  return {
    id,
    name,
    aliases: [],
    organized: false,
    ignore_auto_tag: false,
    color: null,
    hide_from_pickers: hideFromPickers,
    favorite: false,
    stash_ids: [],
    scene_count: 0,
    audio_count: 0,
    scene_marker_count: 0,
    image_count: 0,
    gallery_count: 0,
    performer_count: 0,
    studio_count: 0,
    group_count: 0,
    parents: [],
    children: [],
  };
}

function renderWithIntl(node: React.ReactNode) {
  return renderToStaticMarkup(
    <MemoryRouter>
      <IntlProvider
        locale="en-GB"
        messages={flattenMessages(messages)}
        onError={() => {}}
      >
        {node}
      </IntlProvider>
    </MemoryRouter>
  );
}

describe("Hidden mark on TagCard and TagListTable", () => {
  it("requests hide_from_pickers in TagListDataFragmentDoc", () => {
    const selections = JSON.stringify(GQL.TagListDataFragmentDoc);
    expect(selections).toContain('"hide_from_pickers"');
  });

  it("shows the Hidden badge on TagCard only when hide_from_pickers is true", () => {
    const hiddenHtml = renderWithIntl(
      <TagCard tag={makeTag("1", "Body Type", true)} zoomIndex={0} />
    );
    expect(hiddenHtml).toContain("tag-hidden-badge");
    expect(hiddenHtml).toContain(">Hidden<");

    const visibleHtml = renderWithIntl(
      <TagCard tag={makeTag("2", "Brunette", false)} zoomIndex={0} />
    );
    expect(visibleHtml).not.toContain("tag-hidden-badge");
    expect(visibleHtml).not.toContain(">Hidden<");
  });

  it("shows the Hidden badge in TagListTable only for hidden tags", () => {
    const hiddenOnlyHtml = renderWithIntl(
      <TagListTable
        tags={[makeTag("1", "Body Type", true)]}
        selectedIds={new Set()}
        onSelectChange={() => {}}
      />
    );
    expect(hiddenOnlyHtml).toContain("Body Type");
    expect(hiddenOnlyHtml).toContain("tag-hidden-badge");
    expect(hiddenOnlyHtml).toContain(">Hidden<");

    const visibleOnlyHtml = renderWithIntl(
      <TagListTable
        tags={[makeTag("2", "Brunette", false)]}
        selectedIds={new Set()}
        onSelectChange={() => {}}
      />
    );
    expect(visibleOnlyHtml).toContain("Brunette");
    expect(visibleOnlyHtml).not.toContain("tag-hidden-badge");
    expect(visibleOnlyHtml).not.toContain(">Hidden<");
  });
});
