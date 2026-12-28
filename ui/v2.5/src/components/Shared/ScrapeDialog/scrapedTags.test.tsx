import React, { isValidElement, ReactElement, ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { SceneScrapeDialog } from "src/components/Scenes/SceneDetails/SceneScrapeDialog";
import StashSearchResult from "src/components/Tagger/scenes/StashSearchResult";
import { initialConfig } from "src/components/Tagger/constants";

const hooks = vi.hoisted(() => ({
  context: {} as Record<string, unknown>,
  states: [] as unknown[],
  index: 0,
  refs: [] as { current: unknown }[],
  refIndex: 0,
  effects: [] as (() => void)[],
  tagCreate: vi.fn(),
  tagUpdate: vi.fn(),
  tagIDSelectProps: [] as Record<string, unknown>[],
  sharedTagSelectProps: [] as Record<string, unknown>[],
  createLinkDialogProps: undefined as
    | {
        tag: GQL.ScrapedTag;
        onClose: (result: {
          create?: GQL.TagCreateInput;
          update?: GQL.TagUpdateInput;
        }) => Promise<void>;
      }
    | undefined,
}));

vi.mock("react", async (original) => {
  const actual = await original<typeof React>();
  const mocked = {
    ...actual,
    useContext: () => hooks.context,
    useMemo: (f: () => unknown) => f(),
    useCallback: (f: unknown) => f,
    useRef: (value: unknown) => {
      const index = hooks.refIndex++;
      hooks.refs[index] ??= { current: value };
      return hooks.refs[index];
    },
    useEffect: (f: () => void) => {
      hooks.effects.push(f);
    },
    useState: (value: unknown) => {
      const index = hooks.index++;
      if (!(index in hooks.states)) {
        hooks.states[index] =
          typeof value === "function" ? (value as () => unknown)() : value;
      }
      return [
        hooks.states[index],
        (next: unknown) => {
          hooks.states[index] =
            typeof next === "function"
              ? (next as (prev: unknown) => unknown)(hooks.states[index])
              : next;
        },
      ];
    },
  };
  return {
    ...mocked,
    default: mocked,
  };
});

vi.mock("react-intl", () => ({
  useIntl: () => ({ formatMessage: ({ id }: { id: string }) => id }),
  FormattedMessage: "message",
}));
vi.mock("src/core/StashService", () => ({
  useTagCreate: () => [hooks.tagCreate],
  useTagUpdate: () => [hooks.tagUpdate],
  usePerformerCreate: () => [vi.fn()],
  useGroupCreate: () => [vi.fn()],
  useStudioCreate: () => [vi.fn()],
  useConfigureUISetting: () => [vi.fn()],
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: { ui: {}, interface: {} },
  }),
  useConfigurationContextOptional: () => null,
}));
vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
  toastOperation: (_toast: unknown, op: () => Promise<void>) => op,
}));
vi.mock("src/patch", () => ({
  PatchComponent: (_: string, component: unknown) => component,
}));
vi.mock("src/utils/scene", () => ({ sceneAgeFromDate: () => undefined }));
vi.mock("src/components/Performers/PerformerSelect", () => ({
  PerformerSelect: "performers",
}));
vi.mock("src/components/Groups/GroupSelect", () => ({ GroupSelect: "groups" }));
vi.mock("src/components/Studios/StudioSelect", () => ({
  StudioSelect: "studios",
}));
vi.mock("src/components/Tags/TagSelect", () => ({
  TagIDSelect: (props: Record<string, unknown>) => {
    hooks.tagIDSelectProps.push(props);
    return null;
  },
}));
vi.mock("src/components/Shared/Select", () => ({
  TagSelect: (props: Record<string, unknown>) => {
    hooks.sharedTagSelectProps.push(props);
    return null;
  },
}));
vi.mock("src/components/Shared/ScrapeDialog/CreateLinkTagDialog", () => ({
  CreateLinkTagDialog: (
    props: NonNullable<typeof hooks.createLinkDialogProps>
  ) => {
    hooks.createLinkDialogProps = props;
    return null;
  },
}));

type Element = ReactElement<Record<string, unknown>>;
function elements(node: ReactNode): Element[] {
  if (Array.isArray(node)) return node.flatMap(elements);
  if (!isValidElement<Record<string, unknown>>(node)) return [];
  const type = node.type;
  if (typeof type === "function") {
    const fn = type as (props: Record<string, unknown>) => ReactNode;
    return [node, ...elements(fn(node.props))];
  }
  return [node, ...elements(node.props.children as ReactNode)];
}

function render<T>(f: () => T) {
  hooks.index = 0;
  hooks.refIndex = 0;
  hooks.tagIDSelectProps = [];
  hooks.sharedTagSelectProps = [];
  hooks.createLinkDialogProps = undefined;
  const ret = f();
  for (const effect of hooks.effects.splice(0)) effect();
  return ret;
}

describe("ScrapeDialog and SceneTagger tag scoping and hidden linked tags", () => {
  beforeEach(() => {
    hooks.states = [];
    hooks.refs = [];
    hooks.effects = [];
    hooks.tagCreate.mockReset();
    hooks.tagUpdate.mockReset();
  });

  it("passes Scene forType to ScrapeDialog TagIDSelect while keeping wrong-type scraped tags and dropping newly linked hidden tags", async () => {
    hooks.context = { mergeDefaults: {} };
    const onClose = vi.fn();

    const renderDialog = () =>
      render(() =>
        SceneScrapeDialog({
          scene: {},
          sceneStudio: null,
          scenePerformers: [],
          sceneTags: [],
          sceneGroups: [],
          scraped: {
            // wrong-type tag matched by server (stored_id set) + unmatched tag
            tags: [
              { name: "Performer Only", stored_id: "42" },
              { name: "Category Alias" },
            ],
          },
          onClose,
        })
      );

    let tree = renderDialog();
    elements(tree);

    // Both original and editable TagIDSelect receive forType = SCENE,
    // and the wrong-type scraped tag ("42") is still offered in the editable picker.
    const editableSelect = hooks.tagIDSelectProps.find(
      (p) => p.isDisabled === false
    );
    expect(editableSelect).toBeDefined();
    expect(editableSelect!.forType).toBe(GQL.TagObjectType.Scene);
    expect(editableSelect!.ids).toEqual(["42"]);

    // Click the link button on the unmatched "Category Alias" badge
    const linkBtn = elements(tree).find(
      (e) =>
        e.props.className === "minimal" && typeof e.props.onClick === "function"
    );
    expect(linkBtn).toBeDefined();
    (linkBtn!.props.onClick as (e: { stopPropagation: () => void }) => void)({
      stopPropagation: vi.fn(),
    });

    tree = renderDialog();
    elements(tree);
    expect(hooks.createLinkDialogProps).toBeDefined();

    // Linking "Category Alias" to a tag with hide_from_pickers: true drops it
    hooks.tagUpdate.mockResolvedValue({
      data: {
        tagUpdate: {
          id: "99",
          name: "Hidden Category",
          hide_from_pickers: true,
        },
      },
    });
    await hooks.createLinkDialogProps!.onClose({
      update: { id: "99", aliases: ["Category Alias"] },
    });

    tree = renderDialog();
    elements(tree);
    const updatedEditable = hooks.tagIDSelectProps.find(
      (p) => p.isDisabled === false
    );
    expect(updatedEditable!.ids).toEqual(["42"]);
  });

  it("passes Scene forType to SceneTagger TagSelect and does not add a tag linked to a hidden tag", async () => {
    let modalCallback:
      | ((result: { update?: GQL.TagUpdateInput }) => void)
      | undefined;
    const updateTag = vi.fn().mockResolvedValue(true); // returns true when hidden

    hooks.context = {
      config: { ...initialConfig, setTags: true, tagOperation: "merge" },
      performerGenders: undefined,
      createTagModal: (
        _t: GQL.ScrapedTag,
        cb: (result: { update?: GQL.TagUpdateInput }) => void
      ) => {
        modalCallback = cb;
      },
      updateTag,
      currentSource: { sourceInput: {} },
    };

    const stashScene = {
      id: "1",
      tags: [],
      files: [],
      locked_fields: [],
      performers: [],
      groups: [],
      scene_markers: [],
      stash_ids: [],
    } as unknown as GQL.SlimSceneDataFragment;

    const scrapedScene = {
      resolved: true,
      tags: [
        { name: "Performer Only", stored_id: "42" },
        { name: "Category Alias" },
      ],
    };

    const renderTaggerResult = () =>
      render(() =>
        StashSearchResult({
          scene: scrapedScene,
          stashScene,
          index: 0,
          isActive: true,
        })
      );

    let tree = renderTaggerResult();
    elements(tree);

    expect(hooks.sharedTagSelectProps).toHaveLength(1);
    expect(hooks.sharedTagSelectProps[0].forType).toBe(GQL.TagObjectType.Scene);
    expect(hooks.sharedTagSelectProps[0].ids).toEqual(["42"]);

    // Click link button on unmatched "Category Alias" badge
    const linkButtons = elements(tree).filter(
      (e) =>
        e.props.className === "minimal" && typeof e.props.onClick === "function"
    );
    expect(linkButtons.length).toBeGreaterThan(0);
    (
      linkButtons[linkButtons.length - 1].props.onClick as (e: {
        stopPropagation: () => void;
      }) => void
    )({ stopPropagation: vi.fn() });

    expect(modalCallback).toBeDefined();
    await modalCallback!({ update: { id: "99", aliases: ["Category Alias"] } });

    tree = renderTaggerResult();
    elements(tree);
    expect(hooks.sharedTagSelectProps[0].ids).toEqual(["42"]);
  });
});
