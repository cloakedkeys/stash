import React, { type ComponentProps } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { ModalComponent } from "../Shared/Modal";
import { BulkUpdateFormGroup, BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { BulkUpdateRating } from "./idsOnlyEdit";
import { EditAudiosDialog } from "../Audios/EditAudiosDialog";
import { EditGalleriesDialog } from "../Galleries/EditGalleriesDialog";
import { EditGroupsDialog } from "../Groups/EditGroupsDialog";
import { EditImagesDialog } from "../Images/EditImagesDialog";
import { EditPerformersDialog } from "../Performers/EditPerformersDialog";
import { EditSceneMarkersDialog } from "../Scenes/EditSceneMarkersDialog";
import { EditScenesDialog } from "../Scenes/EditScenesDialog";
import { EditStudiosDialog } from "../Studios/EditStudiosDialog";
import { EditTagsDialog } from "../Tags/EditTagsDialog";

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  memos: [] as { deps: unknown[] | undefined; value: unknown }[],
  effectDeps: [] as (unknown[] | undefined)[],
  pendingEffects: [] as (() => void)[],
  stateCursor: 0,
  memoCursor: 0,
  effectCursor: 0,
  update: vi.fn(),
}));

function depsChanged(
  prev: unknown[] | undefined,
  next: unknown[] | undefined
): boolean {
  if (!prev || !next || prev.length !== next.length) return true;
  return next.some((dep, i) => !Object.is(dep, prev[i]));
}

vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  const hooks = {
    useMemo: (calculate: () => unknown, deps?: unknown[]) => {
      const index = page.memoCursor++;
      const cached = page.memos[index];
      if (!cached || depsChanged(cached.deps, deps)) {
        const value = calculate();
        page.memos[index] = { deps, value };
        return value;
      }
      return cached.value;
    },
    useEffect: (effect: () => void, deps?: unknown[]) => {
      const index = page.effectCursor++;
      if (
        !(index in page.effectDeps) ||
        depsChanged(page.effectDeps[index], deps)
      ) {
        page.effectDeps[index] = deps;
        page.pendingEffects.push(effect);
      }
    },
    useState: (initial: unknown) => {
      const index = page.stateCursor++;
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
  return { ...actual, ...hooks, default: { ...actual, ...hooks } };
});

const mockIntl = {
  formatMessage: ({ id }: { id: string }) => id,
};

vi.mock("react-intl", () => ({
  useIntl: () => mockIntl,
  FormattedMessage: () => null,
}));

vi.mock("src/core/StashService", () => {
  const types = [
    ["Audio", "Audios"],
    ["Gallery", "Galleries"],
    ["Group", "Groups"],
    ["Image", "Images"],
    ["Performer", "Performers"],
    ["Scene", "Scenes"],
    ["SceneMarker", "SceneMarkers"],
    ["Studio", "Studios"],
    ["Tag", "Tags"],
  ];
  return Object.fromEntries(
    types.flatMap(([type, plural]) => [
      [
        `useBulk${type}Update`,
        (hookInput?: unknown) => [
          (callArg?: { variables?: { input?: unknown } }) =>
            page.update(callArg ?? { variables: { input: hookInput } }),
        ],
      ],
      [`mutateBulk${type}UpdateIDs`, vi.fn()],
      [`evictUpdated${plural}`, vi.fn()],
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
  BulkUpdateFormGroup: ({ children }: { children?: React.ReactNode }) => (
    <>{children}</>
  ),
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

interface IDialogProps {
  selected: never[];
  onClose: (applied: boolean) => void;
}

function makeSharedItem(id: string, nullsOnly = false) {
  return {
    id,
    title: nullsOnly ? "" : "Shared Title",
    code: nullsOnly ? null : "SHARED-CODE",
    details: nullsOnly ? null : "Shared details",
    synopsis: nullsOnly ? null : "Shared synopsis",
    description: nullsOnly ? null : "Shared description",
    director: nullsOnly ? null : "Shared Director",
    photographer: nullsOnly ? null : "Shared Photographer",
    date: null,
    production_date: null,
    favorite: false,
    organized: false,
    ignore_auto_tag: false,
    hide_from_pickers: false,
    rating100: nullsOnly ? null : 80,
    studio: nullsOnly ? null : { id: "9" },
    parent_studio: nullsOnly ? null : { id: "9" },
    primary_tag: { id: "9" },
    gender: nullsOnly ? null : GQL.GenderEnum.Female,
    circumcised: nullsOnly ? null : GQL.CircumcisedEnum.Cut,
    disambiguation: null,
    birthdate: null,
    death_date: null,
    career_start: null,
    career_end: null,
    country: nullsOnly ? null : "US",
    ethnicity: nullsOnly ? null : "Shared Ethnicity",
    eye_color: nullsOnly ? null : "Brown",
    hair_color: nullsOnly ? null : "Black",
    height_cm: nullsOnly ? null : 170,
    weight: nullsOnly ? null : 60,
    penis_length: nullsOnly ? null : 15,
    measurements: nullsOnly ? null : "34-24-34",
    fake_tits: nullsOnly ? null : "No",
    tattoos: nullsOnly ? null : "None",
    piercings: nullsOnly ? null : "None",
    urls: [],
    tags: [],
    parents: [],
    children: [],
    performers: [],
    groups: [],
    galleries: [],
    scenes: [],
    containing_groups: [],
    locked_fields: [],
  };
}

function renderAndFlush(Dialog: React.FC<IDialogProps>, selected: unknown[]) {
  const onClose = vi.fn();
  const pass = () => {
    page.stateCursor = 0;
    page.memoCursor = 0;
    page.effectCursor = 0;
    page.pendingEffects = [];
    const tree = elements(Dialog({ selected: selected as never[], onClose }));
    return tree;
  };

  let tree = pass();
  for (let i = 0; i < 5 && page.pendingEffects.length > 0; i++) {
    const effects = [...page.pendingEffects];
    for (const effect of effects) effect();
    tree = pass();
  }
  return tree;
}

const dialogCases: [string, React.FC<IDialogProps>, string, string][] = [
  ["scenes", EditScenesDialog as React.FC<IDialogProps>, "details", "details"],
  ["audios", EditAudiosDialog as React.FC<IDialogProps>, "details", "details"],
  ["images", EditImagesDialog as React.FC<IDialogProps>, "details", "details"],
  [
    "galleries",
    EditGalleriesDialog as React.FC<IDialogProps>,
    "details",
    "details",
  ],
  [
    "groups",
    EditGroupsDialog as React.FC<IDialogProps>,
    "synopsis",
    "synopsis",
  ],
  [
    "studios",
    EditStudiosDialog as React.FC<IDialogProps>,
    "details",
    "details",
  ],
  [
    "performers",
    EditPerformersDialog as React.FC<IDialogProps>,
    "ethnicity",
    "ethnicity",
  ],
  [
    "scene markers",
    EditSceneMarkersDialog as React.FC<IDialogProps>,
    "title",
    "title",
  ],
  [
    "tags",
    EditTagsDialog as React.FC<IDialogProps>,
    "description",
    "description",
  ],
];

beforeEach(() => {
  page.state = [];
  page.memos = [];
  page.effectDeps = [];
  page.pendingEffects = [];
  vi.clearAllMocks();
  page.update.mockResolvedValue({});
  vi.stubGlobal("document", { body: {} });
});

afterEach(() => vi.unstubAllGlobals());

describe.each(
  dialogCases
)("bulk edit untouched fields: %s (#2499)", (_, Dialog, groupName, inputKey) => {
  it.each([
    ["shared values", false],
    ["shared nulls", true],
  ])("omits untouched %s when only one field is edited", async (_, nullsOnly) => {
    const selected = [
      makeSharedItem("1", nullsOnly),
      makeSharedItem("2", nullsOnly),
    ];
    let tree = renderAndFlush(Dialog, selected);

    const group = tree.find(
      (e) => e.type === BulkUpdateFormGroup && e.props.name === groupName
    );
    expect(group, `form group ${groupName}`).toBeDefined();
    const textInput = elements(group!.props.children as React.ReactNode).find(
      (e) => e.type === BulkUpdateTextInput
    )!.props as unknown as ComponentProps<typeof BulkUpdateTextInput>;

    textInput.valueChanged("updated-value");
    tree = renderAndFlush(Dialog, selected);

    const modal = tree.find((e) => e.type === ModalComponent)!
      .props as unknown as ComponentProps<typeof ModalComponent>;
    await modal.accept!.onClick!();

    expect(page.update).toHaveBeenCalledOnce();
    const rawInput = page.update.mock.calls[0][0].variables.input;
    const serialized = JSON.parse(JSON.stringify(rawInput)) as Record<
      string,
      unknown
    >;

    const nonRelationEntries = Object.entries(serialized).filter(
      ([k, v]) => k !== "ids" && (v === null || typeof v !== "object")
    );
    expect(nonRelationEntries).toEqual([[inputKey, "updated-value"]]);
    expect(serialized.ids).toEqual(["1", "2"]);
  });
});

describe("explicitly clearing shared values still sends null (#2499)", () => {
  it("clears a shared scene rating to null when changed to empty", async () => {
    const selected = [makeSharedItem("1"), makeSharedItem("2")];
    let tree = renderAndFlush(
      EditScenesDialog as React.FC<IDialogProps>,
      selected
    );
    const rating = tree.find((e) => e.type === BulkUpdateRating)!
      .props as unknown as ComponentProps<typeof BulkUpdateRating>;
    rating.onSetRating(undefined);
    tree = renderAndFlush(EditScenesDialog as React.FC<IDialogProps>, selected);

    const modal = tree.find((e) => e.type === ModalComponent)!
      .props as unknown as ComponentProps<typeof ModalComponent>;
    await modal.accept!.onClick!();

    const serialized = JSON.parse(
      JSON.stringify(page.update.mock.calls[0][0].variables.input)
    );
    expect(serialized.rating100).toBeNull();
  });

  it("clears a shared performer height to null when emptied", async () => {
    const selected = [makeSharedItem("1"), makeSharedItem("2")];
    let tree = renderAndFlush(
      EditPerformersDialog as React.FC<IDialogProps>,
      selected
    );
    const heightGroup = tree.find(
      (e) => e.type === BulkUpdateFormGroup && e.props.name === "height"
    )!;
    const heightInput = elements(
      heightGroup.props.children as React.ReactNode
    ).find((e) => e.type === BulkUpdateTextInput)!
      .props as unknown as ComponentProps<typeof BulkUpdateTextInput>;
    heightInput.valueChanged("");
    tree = renderAndFlush(
      EditPerformersDialog as React.FC<IDialogProps>,
      selected
    );

    const modal = tree.find((e) => e.type === ModalComponent)!
      .props as unknown as ComponentProps<typeof ModalComponent>;
    await modal.accept!.onClick!();

    const serialized = JSON.parse(
      JSON.stringify(page.update.mock.calls[0][0].variables.input)
    );
    expect(serialized.height_cm).toBeNull();
  });
});
