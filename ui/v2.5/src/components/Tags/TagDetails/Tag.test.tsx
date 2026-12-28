import type { ComponentProps, ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import messages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";
import TagLoader from "./Tag";

interface IButtonProps {
  children?: ReactNode;
  onClick?: () => void;
  disabled?: boolean;
}

interface IModalProps {
  show?: boolean;
  header?: ReactNode;
  accept?: { text?: string; onClick: () => Promise<void> | void };
  cancel?: { onClick: () => void };
  children?: ReactNode;
}

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  next: 0,
  tag: undefined as GQL.TagDataFragment | undefined,
  bulkUpdate: vi.fn(),
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
  buttons: [] as IButtonProps[],
  modals: [] as IModalProps[],
}));

vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: (initial: unknown) => {
    const i = page.next++;
    if (!(i in page.state)) page.state[i] = initial;
    return [
      page.state[i],
      (value: unknown) => {
        page.state[i] =
          typeof value === "function"
            ? (value as (prev: unknown) => unknown)(page.state[i])
            : value;
      },
    ];
  },
}));

vi.mock("react-bootstrap", async (original) => {
  const rb = await original<typeof import("react-bootstrap")>();
  return {
    ...rb,
    Tabs: ({ children }: { children: ReactNode }) => children,
    Tab: () => null,
    Button: (props: IButtonProps) => {
      page.buttons.push(props);
      return <button type="button">{props.children}</button>;
    },
  };
});

vi.mock("react-router-dom", () => ({
  useHistory: () => ({}),
  Redirect: () => null,
}));
vi.mock("react-helmet", () => ({ Helmet: () => null }));
vi.mock("mousetrap", () => ({ default: { bind: vi.fn(), unbind: vi.fn() } }));
vi.mock("src/patch", () => ({
  PatchComponent: (_name: string, component: unknown) => component,
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({ configuration: { ui: {} } }),
}));
vi.mock("src/hooks/CurrentUser", () => ({
  useCanModify: () => true,
  useCanAdminister: () => true,
}));
vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ success: page.toastSuccess, error: page.toastError }),
}));
vi.mock("src/hooks/detailsPanel", () => ({
  useLoadStickyHeader: () => false,
}));
vi.mock("src/hooks/scrollToTop", () => ({
  useScrollToTopOnMount: () => {},
}));
vi.mock("src/core/StashService", () => ({
  useFindTag: () => ({ data: { findTag: page.tag }, loading: false }),
  useTagUpdate: () => [vi.fn()],
  useTagUserDataUpdate: () => [vi.fn()],
  useTagDestroy: () => [vi.fn()],
  useBulkTagUpdate: () => [page.bulkUpdate],
  mutateMetadataAutoTag: vi.fn(),
}));
vi.mock("src/components/Shared/Modal", () => ({
  ModalComponent: (props: IModalProps) => {
    page.modals.push(props);
    return props.show ? (
      <div className="shown-modal">{props.children}</div>
    ) : null;
  },
  useEscapeToCancel: () => ({}),
}));
vi.mock("src/components/Shared/DetailsEditNavbar", () => ({
  DetailsEditNavbar: ({ customButtons }: { customButtons?: ReactNode }) => (
    <div className="custom-buttons">{customButtons}</div>
  ),
}));
vi.mock("./TagDetailsPanel", () => ({
  TagDetailsPanel: () => null,
  CompressedTagDetailsPanel: () => null,
}));
vi.mock("./TagEditPanel", () => ({ TagEditPanel: () => null }));
vi.mock("./TagScenesPanel", () => ({ TagScenesPanel: () => null }));
vi.mock("./TagAudiosPanel", () => ({ TagAudiosPanel: () => null }));
vi.mock("./TagMarkersPanel", () => ({ TagMarkersPanel: () => null }));
vi.mock("./TagImagesPanel", () => ({ TagImagesPanel: () => null }));
vi.mock("./TagPerformersPanel", () => ({ TagPerformersPanel: () => null }));
vi.mock("./TagStudiosPanel", () => ({ TagStudiosPanel: () => null }));
vi.mock("./TagGalleriesPanel", () => ({ TagGalleriesPanel: () => null }));
vi.mock("./TagGroupsPanel", () => ({ TagGroupsPanel: () => null }));
vi.mock("../TagMergeDialog", () => ({ TagMergeModal: () => null }));
vi.mock("src/components/Shared/DetailImage", () => ({
  DetailImage: () => null,
}));
vi.mock("src/components/Shared/DetailsPage/BackgroundImage", () => ({
  BackgroundImage: () => null,
}));
vi.mock("src/components/Shared/DetailsPage/Tabs", () => ({
  TabTitleCounter: () => null,
  useTabKey: () => ({ activeTabKey: "scenes", setTabKey: vi.fn() }),
}));
vi.mock("src/components/Shared/DetailsPage/DetailTitle", () => ({
  DetailTitle: () => null,
}));
vi.mock("src/components/Shared/CollapseButton", () => ({
  ExpandCollapseButton: () => null,
}));
vi.mock("src/components/Scenes/SceneDetails/OrganizedButton", () => ({
  OrganizedButton: () => null,
}));
vi.mock("src/components/Shared/FavoriteIcon", () => ({
  FavoriteIcon: () => null,
}));
vi.mock("src/components/Shared/DetailsPage/AliasList", () => ({
  AliasList: () => null,
}));
vi.mock("src/components/Shared/DetailsPage/HeaderImage", () => ({
  HeaderImage: () => null,
}));

function makeTag(
  overrides: Partial<GQL.TagDataFragment> = {}
): GQL.TagDataFragment {
  return {
    id: "10",
    name: "Hair",
    aliases: [],
    organized: false,
    ignore_auto_tag: false,
    color: "#ff5500",
    hide_from_pickers: false,
    applies_to: [],
    favorite: false,
    stash_ids: [],
    scene_count: 0,
    scene_count_all: 0,
    audio_count: 0,
    audio_count_all: 0,
    scene_marker_count: 0,
    scene_marker_count_all: 0,
    image_count: 0,
    image_count_all: 0,
    gallery_count: 0,
    gallery_count_all: 0,
    performer_count: 0,
    performer_count_all: 0,
    studio_count: 0,
    studio_count_all: 0,
    group_count: 0,
    group_count_all: 0,
    parents: [],
    children: [],
    custom_fields: {},
    ...overrides,
  };
}

function renderPage() {
  page.next = 0;
  page.buttons = [];
  page.modals = [];
  return renderToStaticMarkup(
    <IntlProvider
      locale="en-GB"
      messages={flattenMessages(messages)}
      onError={() => {}}
    >
      <TagLoader
        {...({
          match: { params: { id: "10" } },
          location: {},
        } as ComponentProps<typeof TagLoader>)}
      />
    </IntlProvider>
  );
}

describe("Apply color to child tags on TagPage", () => {
  beforeEach(() => {
    page.state = [];
    page.bulkUpdate.mockReset();
    page.toastSuccess.mockReset();
    page.toastError.mockReset();
  });

  it("hides the action when the tag has no color or no direct children", () => {
    page.tag = makeTag({
      color: null,
      children: [
        {
          id: "21",
          name: "Blonde",
          aliases: [],
          parent_count: 1,
          child_count: 0,
          stash_ids: [],
        },
      ],
    });
    expect(renderPage()).not.toContain("Apply color to sub-tags");

    page.state = [];
    page.tag = makeTag({ color: "#ff5500", children: [] });
    expect(renderPage()).not.toContain("Apply color to sub-tags");
  });

  it("confirms with direct child count and updates direct children via bulkTagUpdate", async () => {
    page.bulkUpdate.mockResolvedValue({ data: { bulkTagUpdate: [] } });
    page.tag = makeTag({
      color: "#ff5500",
      children: [
        {
          id: "21",
          name: "Blonde",
          aliases: [],
          parent_count: 1,
          child_count: 3,
          stash_ids: [],
        },
        {
          id: "22",
          name: "Brunette",
          aliases: [],
          parent_count: 1,
          child_count: 0,
          stash_ids: [],
        },
      ],
    });

    const initialHtml = renderPage();
    expect(initialHtml).toContain("Apply color to sub-tags");

    // Second custom button after Merge...
    const applyButton = page.buttons[1];
    expect(applyButton).toBeDefined();
    applyButton.onClick?.();

    const modalHtml = renderPage();
    expect(modalHtml).toContain("2 direct sub-tags");
    expect(page.bulkUpdate).not.toHaveBeenCalled();

    const openModal = page.modals.find((m) => m.show);
    expect(openModal).toBeDefined();
    await openModal!.accept!.onClick();

    expect(page.bulkUpdate).toHaveBeenCalledExactlyOnceWith({
      variables: {
        input: {
          ids: ["21", "22"],
          color: "#ff5500",
        },
      },
    });
    expect(page.toastSuccess).toHaveBeenCalledOnce();
  });
});
