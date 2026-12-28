import type { ComponentProps } from "react";
import { print } from "graphql";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import TextUtils from "src/utils/text";
import { SceneCard } from "./SceneCard";
import { SceneListTable } from "./SceneListTable";
import type { GridCard } from "../Shared/GridCard/GridCard";
import type { ListTable } from "../List/ListTable";

const captured = vi.hoisted(() => ({
  gridCards: [] as ComponentProps<typeof GridCard>[],
}));

vi.mock("./PreviewScrubber", () => ({ PreviewScrubber: () => null }));
vi.mock("src/core/StashService", () => ({
  useSceneUserDataUpdate: () => [vi.fn()],
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({ configuration: undefined }),
}));
vi.mock("src/hooks/useTableColumns", () => ({
  useTableColumns: () => ({
    selectedColumns: ["duration"],
    saveColumns: vi.fn(),
  }),
}));
vi.mock("../Shared/Rating/RatingSystem", () => ({ RatingSystem: () => null }));
vi.mock("../Shared/GridCard/GridCard", () => ({
  GridCard: (props: ComponentProps<typeof GridCard>) => {
    captured.gridCards.push(props);
    return <div>{props.image}</div>;
  },
}));
vi.mock("../List/ListTable", () => ({
  ListTable: ({ items, renderCell }: ComponentProps<typeof ListTable>) => (
    <div>
      {items.map((item, i) => (
        <span key={item.id} data-id={item.id}>
          {renderCell({ value: "duration", label: "Duration" }, item, i)}
        </span>
      ))}
    </div>
  ),
}));

function makeScene({
  id = "1",
  fileDuration = 60,
  start_time = null as number | null,
  end_time = null as number | null,
  resume_time = null as number | null,
  hasFile = true,
} = {}) {
  return {
    id,
    title: `Scene ${id}`,
    start_time,
    end_time,
    resume_time,
    files: hasFile
      ? [
          {
            id: "100",
            path: "/video.mp4",
            size: 1024,
            duration: fileDuration,
            width: 1920,
            height: 1080,
            fingerprints: [],
          },
        ]
      : [],
    paths: {},
    groups: [],
    tags: [],
    galleries: [],
    performers: [],
    scene_markers: [],
  } as unknown as GQL.SlimSceneDataFragment;
}

function renderCard(scene: GQL.SlimSceneDataFragment) {
  captured.gridCards = [];
  const html = renderToStaticMarkup(
    <IntlProvider locale="en" messages={{}} onError={() => {}}>
      <MemoryRouter>
        <SceneCard scene={scene} />
      </MemoryRouter>
    </IntlProvider>
  );
  return { html, gridCard: captured.gridCards[0] };
}

function renderTable(scenes: GQL.SlimSceneDataFragment[]) {
  return renderToStaticMarkup(
    <IntlProvider locale="en" messages={{}} onError={() => {}}>
      <MemoryRouter>
        <SceneListTable
          scenes={scenes}
          selectedIds={new Set()}
          onSelectChange={() => {}}
        />
      </MemoryRouter>
    </IntlProvider>
  );
}

describe("part scene duration on cards and list (#2268)", () => {
  beforeEach(() => {
    captured.gridCards = [];
  });

  it("queries start_time and end_time in SlimSceneData", () => {
    const query = print(GQL.SlimSceneDataFragmentDoc);
    expect(query).toMatch(/\bstart_time\b/);
    expect(query).toMatch(/\bend_time\b/);
  });

  it.each([
    ["bounded part (10s..30s of 60s)", 10, 30, 20],
    ["start-only part (15s..end of 60s)", 15, null, 45],
    ["end-only part (0..25s of 60s)", null, 25, 25],
    ["whole file (60s)", null, null, 60],
  ])("shows playback duration on SceneCard badge and GridCard prop for %s", (_, start_time, end_time, expectedDuration) => {
    const scene = makeScene({
      fileDuration: 60,
      start_time,
      end_time,
      resume_time: 10,
    });
    const { html, gridCard } = renderCard(scene);

    expect(gridCard.duration).toBe(expectedDuration);
    expect(gridCard.resumeTime).toBe(10);
    expect(html).toContain(
      `<span class="overlay-duration">${TextUtils.secondsToTimestamp(
        expectedDuration
      )}</span>`
    );
    if (expectedDuration !== 60) {
      expect(html).not.toContain(TextUtils.secondsToTimestamp(60));
    }
  });

  it("omits duration on SceneCard when the scene has no files", () => {
    const { html, gridCard } = renderCard(makeScene({ hasFile: false }));
    expect(gridCard.duration).toBeUndefined();
    expect(html).not.toContain("overlay-duration");
  });

  it("shows each scene's playback duration in SceneListTable", () => {
    const html = renderTable([
      makeScene({ id: "part", fileDuration: 60, start_time: 10, end_time: 30 }),
      makeScene({ id: "start-only", fileDuration: 60, start_time: 15 }),
      makeScene({ id: "end-only", fileDuration: 60, end_time: 25 }),
      makeScene({ id: "whole", fileDuration: 60 }),
      makeScene({ id: "fileless", hasFile: false }),
    ]);

    expect(html).toContain(
      `<span data-id="part">${TextUtils.secondsToTimestamp(20)}</span>`
    );
    expect(html).toContain(
      `<span data-id="start-only">${TextUtils.secondsToTimestamp(45)}</span>`
    );
    expect(html).toContain(
      `<span data-id="end-only">${TextUtils.secondsToTimestamp(25)}</span>`
    );
    expect(html).toContain(
      `<span data-id="whole">${TextUtils.secondsToTimestamp(60)}</span>`
    );
    expect(html).toContain('<span data-id="fileless"></span>');
  });
});
