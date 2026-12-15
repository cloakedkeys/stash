import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { expect, it, vi } from "vitest";
import type {
  PerformerDataFragment,
  TagListDataFragment,
} from "src/core/generated-graphql";
import { PerformerCard } from "../../Performers/PerformerCard";
import { TagCard } from "../../Tags/TagCard";

// Isolate the two card footers, including the empty-count case.
vi.mock("./GridCard", () => ({
  GridCard: ({ popovers }: { popovers: React.ReactNode }) => popovers,
}));
vi.mock("src/core/StashService", () => ({}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({}),
}));
vi.mock("../PopoverCountButton", () => ({ PopoverCountButton: () => null }));

it.each([
  true,
  false,
])("shows the box only on organized cards (organized = %s)", (organized) => {
  const performer = {
    id: "1",
    tags: [],
    organized,
  } as unknown as PerformerDataFragment;
  const tag = { id: "2", name: "Test", organized } as TagListDataFragment;
  for (const card of [
    <PerformerCard key="performer" performer={performer} />,
    <TagCard key="tag" tag={tag} zoomIndex={0} />,
  ]) {
    const html = renderToStaticMarkup(
      <IntlProvider locale="en" messages={{ organized: "Organized" }}>
        {card}
      </IntlProvider>
    );
    expect(html.includes('data-icon="box"')).toBe(organized);
    expect(html.includes('aria-label="Organized"')).toBe(organized);
  }
});
