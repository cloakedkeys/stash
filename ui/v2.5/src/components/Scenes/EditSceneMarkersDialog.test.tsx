import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import type { ComponentProps, PropsWithChildren } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import type { MultiSet } from "../Shared/MultiSet";
import type { RatingSystem } from "../Shared/Rating/RatingSystem";
import { EditSceneMarkersDialog } from "./EditSceneMarkersDialog";

type Accept = { onClick: () => Promise<void> | void };

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  next: 0,
  multiSets: [] as ComponentProps<typeof MultiSet>[],
  ratings: [] as ComponentProps<typeof RatingSystem>[],
  accept: undefined as Accept | undefined,
  update: vi.fn(),
}));

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: (initial: unknown) => {
    const index = page.next++;
    if (!(index in page.state)) page.state[index] = initial;
    return [
      page.state[index],
      (value: unknown) => {
        page.state[index] =
          typeof value === "function" ? value(page.state[index]) : value;
      },
    ];
  },
}));
vi.mock("src/core/StashService", () => ({
  evictUpdatedSceneMarkers: vi.fn(),
  mutateBulkSceneMarkerUpdateIDs: vi.fn(),
  useBulkSceneMarkerUpdate: () => [page.update],
}));
vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));
vi.mock("../Shared/Modal", () => ({
  ModalComponent: (props: PropsWithChildren<{ accept: Accept }>) => {
    page.accept = props.accept;
    return <div>{props.children}</div>;
  },
}));
vi.mock("../Shared/MultiSet", () => ({
  MultiSet: (props: ComponentProps<typeof MultiSet>) => {
    page.multiSets.push(props);
    return null;
  },
}));
vi.mock("../Shared/Rating/RatingSystem", () => ({
  RatingSystem: (props: ComponentProps<typeof RatingSystem>) => {
    page.ratings.push(props);
    return null;
  },
}));
vi.mock("../Shared/Select", () => ({ TagSelect: () => null }));
vi.mock("../Shared/BulkUpdate", () => ({
  BulkUpdateFormGroup: (props: PropsWithChildren) => <>{props.children}</>,
  BulkUpdateTextInput: () => null,
}));

const markers = [
  {
    id: "1",
    title: "a",
    rating100: null,
    primary_tag: { id: "9", name: "Tag" },
    tags: [],
    performers: [{ id: "5", name: "Five" }],
  },
  {
    id: "2",
    title: "b",
    rating100: null,
    primary_tag: { id: "9", name: "Tag" },
    tags: [],
    performers: [{ id: "5", name: "Five" }],
  },
] as unknown as GQL.SceneMarkerDataFragment[];

function render(selected = markers) {
  page.next = 0;
  page.multiSets = [];
  page.ratings = [];
  renderToStaticMarkup(
    <IntlProvider locale="en-GB" onError={() => {}}>
      <EditSceneMarkersDialog selected={selected} onClose={() => {}} />
    </IntlProvider>
  );
}

function performersSet() {
  const set = page.multiSets.find((m) => m.type === "performers");
  expect(set).toBeDefined();
  return set!;
}

// the selects are put on the page's body
vi.stubGlobal("document", { body: {} });

beforeEach(() => {
  page.state = [];
  vi.clearAllMocks();
  page.update.mockResolvedValue({});
});

it("bulk edits the markers' performers and the user's rating (DF-5)", async () => {
  render();
  expect(performersSet().existingIds).toEqual(["5"]);

  performersSet().onSetMode(GQL.BulkUpdateIdMode.Set);
  performersSet().onUpdate(["7"]);
  page.ratings[0].onSetRating?.(60);
  render();

  await page.accept!.onClick();
  const input = page.update.mock.calls[0][0].variables.input;
  expect(input.ids).toEqual(["1", "2"]);
  expect(input.performer_ids).toEqual({
    mode: GQL.BulkUpdateIdMode.Set,
    ids: ["7"],
  });
  expect(input.rating100).toBe(60);
});

it("leaves the performers and differing ratings alone when they aren't changed", async () => {
  render([{ ...markers[0], rating100: 20 }, markers[1]]);
  await page.accept!.onClick();
  const input = page.update.mock.calls[0][0].variables.input;
  expect(input.performer_ids).toEqual({ mode: GQL.BulkUpdateIdMode.Add });
  expect(input.rating100).toBeUndefined();
});
