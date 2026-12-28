import React, { type ComponentProps } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { ChunkedRunDialog } from "./ChunkedRunDialog";
import { BulkUpdateRating } from "./idsOnlyEdit";
import { ModalComponent } from "../Shared/Modal";
import { BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { EditAudiosDialog } from "../Audios/EditAudiosDialog";
import { EditGalleriesDialog } from "../Galleries/EditGalleriesDialog";
import { EditGroupsDialog } from "../Groups/EditGroupsDialog";
import { EditImagesDialog } from "../Images/EditImagesDialog";
import { EditPerformersDialog } from "../Performers/EditPerformersDialog";
import { EditSceneMarkersDialog } from "../Scenes/EditSceneMarkersDialog";
import { EditStudiosDialog } from "../Studios/EditStudiosDialog";
import { EditTagsDialog } from "../Tags/EditTagsDialog";

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  next: 0,
  update: vi.fn(),
  updateIDs: vi.fn(),
  evict: vi.fn(),
}));
vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  const hooks = {
    useMemo: (calculate: () => unknown) => calculate(),
    useEffect: () => {},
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
  };
  // some dialogs call React.useState
  return { ...actual, ...hooks, default: { ...actual, ...hooks } };
});
vi.mock("react-intl", () => ({
  useIntl: () => ({
    formatMessage: ({ id }: { id: string }, values?: object) =>
      values ? `${id} ${JSON.stringify(values)}` : id,
  }),
  FormattedMessage: () => null,
}));
vi.mock("src/core/StashService", () => {
  const types = [
    ["Audio", "Audios"],
    ["Gallery", "Galleries"],
    ["Group", "Groups"],
    ["Image", "Images"],
    ["Performer", "Performers"],
    ["SceneMarker", "SceneMarkers"],
    ["Studio", "Studios"],
    ["Tag", "Tags"],
  ];
  return Object.fromEntries(
    types.flatMap(([type, plural]) => [
      [`useBulk${type}Update`, () => [page.update]],
      [`mutateBulk${type}UpdateIDs`, page.updateIDs],
      [`evictUpdated${plural}`, page.evict],
    ])
  );
});
vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), toast: vi.fn() }),
}));
vi.mock("src/hooks/CurrentUser", () => ({ useIsAdmin: () => true }));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: { interface: { sfwContentMode: false } },
  }),
}));
vi.mock("../Shared/Select", () => ({
  StudioSelect: () => null,
  TagSelect: () => null,
}));
vi.mock("../Shared/Modal", () => ({ ModalComponent: () => null }));
vi.mock("../Shared/MultiSet", () => ({
  MultiSet: () => null,
  MultiSetModeButtons: () => null,
}));
vi.mock("../Shared/URLField", () => ({ URLListInput: () => null }));
vi.mock("../Shared/CountrySelect", () => ({ CountrySelect: () => null }));
vi.mock("../Shared/Rating/RatingSystem", () => ({ RatingSystem: () => null }));
vi.mock("../Shared/IndeterminateCheckbox", () => ({
  IndeterminateCheckbox: () => null,
}));
vi.mock("../Shared/BulkUpdate", () => ({
  BulkUpdateFormGroup: () => null,
  BulkUpdateTextInput: () => null,
}));
vi.mock("../Shared/DateInput", () => ({ BulkUpdateDateInput: () => null }));
vi.mock("../Groups/ContainingGroupsMultiSet", () => ({
  ContainingGroupsMultiSet: () => null,
}));
vi.mock("src/utils/yup", () => ({ getDateError: () => undefined }));
vi.mock("./ChunkedRunDialog", () => ({ ChunkedRunDialog: () => null }));

type Element = React.ReactElement<Record<string, unknown>>;

function elements(node: React.ReactNode): Element[] {
  return React.Children.toArray(node).flatMap((child) =>
    React.isValidElement<Record<string, unknown>>(child)
      ? [child, ...elements(child.props.children as React.ReactNode)]
      : []
  );
}

// a selection of more than 1,000 results: their ids only
const ids = Array.from({ length: 1001 }, (_, i) => String(i + 1));
const selected = ids.map((id) => ({ id }));

interface IDialog {
  selected: never[];
  onClose: (applied: boolean) => void;
  idsOnly?: boolean;
}

const dialogs: [string, React.FC<IDialog>, string, string, boolean][] = [
  ["audio", EditAudiosDialog as React.FC<IDialog>, "audio", "audios", true],
  [
    "galleries",
    EditGalleriesDialog as React.FC<IDialog>,
    "gallery",
    "galleries",
    true,
  ],
  ["groups", EditGroupsDialog as React.FC<IDialog>, "group", "groups", true],
  ["images", EditImagesDialog as React.FC<IDialog>, "image", "images", true],
  [
    "performers",
    EditPerformersDialog as React.FC<IDialog>,
    "performer",
    "performers",
    true,
  ],
  [
    "markers",
    EditSceneMarkersDialog as React.FC<IDialog>,
    "scene marker",
    "markers",
    false,
  ],
  [
    "studios",
    EditStudiosDialog as React.FC<IDialog>,
    "studio",
    "studios",
    true,
  ],
  ["tags", EditTagsDialog as React.FC<IDialog>, "tag", "tags", false],
];

beforeEach(() => {
  page.state = [];
  page.next = 0;
  vi.clearAllMocks();
  page.updateIDs.mockResolvedValue({});
  vi.stubGlobal("document", { body: {} });
});
afterEach(() => vi.unstubAllGlobals());

describe.each(
  dialogs
)("editing more than 1,000 %s", (_, Dialog, typeName, pluralId, hasRating) => {
  const onClose = vi.fn();

  function render() {
    page.next = 0;
    const tree = elements(
      Dialog({ selected: selected as never[], onClose, idsOnly: true })
    );
    // biome-ignore lint/suspicious/noExplicitAny: any component's props
    const find = <C extends React.FC<any>>(type: C) =>
      tree.find((e) => e.type === type)?.props as ComponentProps<C> | undefined;
    return {
      tree,
      modal: find(ModalComponent),
      run: find(ChunkedRunDialog),
      text: find(BulkUpdateTextInput),
      rating: find(BulkUpdateRating),
    };
  }

  async function apply() {
    await render().modal!.accept!.onClick!();
    const run = render().run;
    expect(run, "the edit is applied in parts").toBeDefined();
    await run!.apply(["1", "2"]);
    return { run: run!, input: page.updateIDs.mock.calls[0][0] };
  }

  it("says the values aren't shown, and how many it applies to", () => {
    const { modal, tree } = render();
    const values = JSON.stringify({ count: 1001, entity: pluralId });
    expect(modal!.accept!.text).toBe(`actions.apply_to_count ${values}`);
    const note = `dialogs.bulk_edit_ids_only ${values}`;
    expect(tree.some((e) => [e.props.children].flat().includes(note))).toBe(
      true
    );
  });

  it("sends only the field that was changed, to the ids, in parts", async () => {
    render().text!.valueChanged("changed");
    const { run, input } = await apply();
    expect(page.update).not.toHaveBeenCalled();
    expect(run.ids).toEqual(ids);
    expect(input.ids).toEqual(["1", "2"]);
    const changed = Object.entries(input).filter(
      ([key, value]) =>
        key !== "ids" && value !== undefined && typeof value !== "object"
    );
    expect(changed).toEqual([[expect.any(String), "changed"]]);
    expect(input.rating100).toBeUndefined();
  });

  it("counts an item the server no longer has as missing", async () => {
    const { run } = await apply();
    const missing = new Error(`${typeName} with id 5 not found`);
    expect(run.isMissing!("5", missing)).toBe(true);
    expect(run.isMissing!("6", missing)).toBe(false);
  });

  it("drops the cached items once the run has ended", async () => {
    const { run } = await apply();
    run.onDone!({
      total: 1001,
      applied: 1001,
      missing: [],
      failed: [],
      stopped: false,
    });
    expect(page.evict).toHaveBeenCalledWith(ids);
  });

  it("warns that Overwrite replaces the values of all of them", () => {
    const warned = () =>
      elements(
        render().tree.flatMap((e) => [e, e.props.warning as React.ReactNode])
      ).some((e) =>
        [e.props.children]
          .flat()
          .some(
            (c) =>
              typeof c === "string" &&
              c.startsWith("dialogs.bulk_edit_set_replaces")
          )
      );
    expect(warned()).toBe(false);
    // the first list of related items: a MultiSet, or the tags dialog's
    const set =
      render().tree.find((e) => typeof e.props.onSetMode === "function") ??
      render().tree.find((e) => typeof e.props.setTagIDs === "function");
    if (set!.props.onSetMode) {
      (set!.props.onSetMode as (m: GQL.BulkUpdateIdMode) => void)(
        GQL.BulkUpdateIdMode.Set
      );
    } else {
      (
        set!.props.setTagIDs as (
          f: (v: GQL.BulkUpdateIds) => GQL.BulkUpdateIds
        ) => void
      )((v) => ({ ...v, mode: GQL.BulkUpdateIdMode.Set }));
    }
    expect(warned()).toBe(true);
  });

  it.runIf(hasRating)("removes the rating when it was cleared", async () => {
    render().rating!.onSetRating(60);
    render().rating!.onSetRating(undefined);
    const { input } = await apply();
    expect(input.rating100).toBeNull();
  });

  it.runIf(hasRating)("sends a rating that was set", async () => {
    render().rating!.onSetRating(60);
    const { input } = await apply();
    expect(input.rating100).toBe(60);
  });
});

describe("overwriting without the current values", () => {
  it("removes all containing groups when Overwrite is left empty", async () => {
    page.next = 0;
    const tree = () =>
      elements(
        (EditGroupsDialog as React.FC<IDialog>)({
          selected: selected as never[],
          onClose: vi.fn(),
          idsOnly: true,
        })
      );
    const { ContainingGroupsMultiSet } = await import(
      "../Groups/ContainingGroupsMultiSet"
    );
    page.next = 0;
    const set = tree().find((e) => e.type === ContainingGroupsMultiSet)!
      .props as { onSetMode: (mode: GQL.BulkUpdateIdMode) => void };
    set.onSetMode(GQL.BulkUpdateIdMode.Set);
    page.next = 0;
    const modal = tree().find((e) => e.type === ModalComponent)!.props as {
      accept: { onClick: () => void };
    };
    await modal.accept.onClick();
    page.next = 0;
    const run = tree().find((e) => e.type === ChunkedRunDialog)!.props as {
      apply: (ids: string[]) => Promise<unknown>;
    };
    await run.apply(["1"]);
    expect(page.updateIDs.mock.calls[0][0].containing_groups).toEqual({
      mode: GQL.BulkUpdateIdMode.Set,
      groups: [],
    });
  });
});
