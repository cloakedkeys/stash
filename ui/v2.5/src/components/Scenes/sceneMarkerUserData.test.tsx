import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { MemoryRouter } from "react-router-dom";
import type { ComponentProps } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import messages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";
import type { RatingSystem } from "src/components/Shared/Rating/RatingSystem";
import type { OCounterButton } from "./SceneDetails/OCounterButton";
import { ListFilterModel } from "src/models/list-filter/filter";
import { SceneMarkerUserData } from "./SceneMarkerUserData";
import { SceneMarkerCard } from "./SceneMarkerCard";

const page = vi.hoisted(() => ({
  rating: [] as ComponentProps<typeof RatingSystem>[],
  o: [] as ComponentProps<typeof OCounterButton>[],
  updateUserData: vi.fn(),
  incrementO: vi.fn(),
  decrementO: vi.fn(),
  resetO: vi.fn(),
  oIDs: [] as string[],
}));

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
vi.mock("./SceneCard", () => ({ ScenePreview: () => null }));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: { interface: {}, ui: {} },
  }),
}));
vi.mock("src/hooks/Toast", () => ({ useToast: () => ({ error: vi.fn() }) }));
vi.mock("src/components/Shared/Rating/RatingSystem", () => ({
  RatingSystem: (props: ComponentProps<typeof RatingSystem>) => {
    page.rating.push(props);
    return null;
  },
}));
vi.mock("./SceneDetails/OCounterButton", () => ({
  OCounterButton: (props: ComponentProps<typeof OCounterButton>) => {
    page.o.push(props);
    return null;
  },
}));
vi.mock("src/core/StashService", () => ({
  useSceneMarkerUserDataUpdate: () => [page.updateUserData],
  useSceneMarkerIncrementO: (id: string) => {
    page.oIDs.push(id);
    return [page.incrementO];
  },
  useSceneMarkerDecrementO: () => [page.decrementO],
  useSceneMarkerResetO: () => [page.resetO],
}));

const marker = {
  __typename: "SceneMarker",
  id: "1",
  title: "A marker",
  seconds: 10,
  end_seconds: null,
  stream: "",
  preview: "",
  screenshot: "",
  rating100: 80,
  o_counter: 3,
  scene: { id: "2", title: "A scene", files: [], performers: [] },
  primary_tag: { id: "4", name: "Primary" },
  tags: [],
  performers: [],
} as unknown as GQL.SceneMarkerDataFragment;

function render(node: React.ReactNode) {
  return renderToStaticMarkup(
    <IntlProvider locale="en-GB" messages={flattenMessages(messages)}>
      <MemoryRouter>{node}</MemoryRouter>
    </IntlProvider>
  );
}

beforeEach(() => {
  page.rating.length = 0;
  page.o.length = 0;
  page.oIDs.length = 0;
  vi.clearAllMocks();
});

describe("a marker's rating and O-count (DF-5)", () => {
  it("shows the current user's rating and count, and saves changes as theirs", async () => {
    render(<SceneMarkerUserData marker={marker} />);
    expect(page.rating[0].value).toBe(80);
    expect(page.o[0].value).toBe(3);
    expect(page.oIDs).toEqual(["1"]);

    page.rating[0].onSetRating?.(60);
    await Promise.resolve();
    expect(page.updateUserData).toHaveBeenCalledWith({
      variables: { input: { id: "1", rating100: 60 } },
    });

    page.rating[0].onSetRating?.(null);
    await Promise.resolve();
    expect(page.updateUserData).toHaveBeenLastCalledWith({
      variables: { input: { id: "1", rating100: null } },
    });

    await page.o[0].onIncrement();
    await page.o[0].onDecrement();
    await page.o[0].onReset();
    expect(page.incrementO).toHaveBeenCalledTimes(1);
    expect(page.decrementO).toHaveBeenCalledTimes(1);
    expect(page.resetO).toHaveBeenCalledTimes(1);
  });

  it("shows the rating and count on the card", () => {
    const html = render(<SceneMarkerCard marker={marker} />);
    expect(html).toContain('data-rating100="80"');
    expect(html).toContain("<span>3</span>");

    const plain = render(
      <SceneMarkerCard marker={{ ...marker, rating100: null, o_counter: 0 }} />
    );
    expect(plain).not.toContain("rating-banner");
    expect(plain).not.toContain("<span>3</span>");
  });

  it("filters and sorts the marker list on them", () => {
    const filter = new ListFilterModel(GQL.FilterMode.SceneMarkers);
    const types = filter.options.criterionOptions.map((o) => o.type);
    expect(types).toEqual(expect.arrayContaining(["rating100", "o_counter"]));
    const sorts = filter.options.sortByOptions.map((o) => o.value);
    expect(sorts).toEqual(expect.arrayContaining(["rating", "o_counter"]));

    filter.sortBy = "o_counter";
    expect(filter.makeFindFilter().sort).toBe("o_counter");
  });
});
