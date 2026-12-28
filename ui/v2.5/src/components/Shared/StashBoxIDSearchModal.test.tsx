import React, { type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  cursor: 0,
  effects: [] as (() => void)[],
  children: null as ReactNode,
  searchButtonOnClick: undefined as undefined | (() => Promise<void> | void),
  performerQuery: vi.fn(),
  sceneQuery: vi.fn(),
  studioQuery: vi.fn(),
  tagQuery: vi.fn(),
  toastError: vi.fn(),
}));

vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  return {
    ...actual,
    useState: (initial: unknown) => {
      const index = page.cursor++;
      if (!(index in page.state)) page.state[index] = initial;
      return [
        page.state[index],
        (value: unknown) => {
          page.state[index] = value;
        },
      ];
    },
    useEffect: (effect: () => void) => {
      page.effects.push(effect);
    },
    useCallback: <T extends (...args: never[]) => unknown>(fn: T) => fn,
  };
});

vi.mock("src/core/StashService", () => ({
  stashBoxPerformerQuery: (...args: unknown[]) => page.performerQuery(...args),
  stashBoxSceneQuery: (...args: unknown[]) => page.sceneQuery(...args),
  stashBoxStudioQuery: (...args: unknown[]) => page.studioQuery(...args),
  stashBoxTagQuery: (...args: unknown[]) => page.tagQuery(...args),
}));

vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ error: page.toastError }),
}));

vi.mock("src/components/Shared/Modal", () => ({
  ModalComponent: ({ children }: { children: ReactNode }) => {
    page.children = children;
    return <div>{children}</div>;
  },
}));

vi.mock("react-bootstrap", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-bootstrap")>();
  return {
    ...actual,
    Button: (props: {
      onClick?: () => Promise<void> | void;
      disabled?: boolean;
      title?: string;
      children?: ReactNode;
    }) => {
      page.searchButtonOnClick = props.onClick;
      return (
        <button
          type="button"
          disabled={props.disabled}
          title={props.title}
          onClick={props.onClick}
        >
          {props.children}
        </button>
      );
    },
  };
});

import StashBoxIDSearchModal, {
  type StashBoxEntityType,
} from "./StashBoxIDSearchModal";

type ElementProps = {
  children?: ReactNode;
  className?: string;
  type?: string;
  onClick?: () => void;
};

function collectElements(node: ReactNode): React.ReactElement<ElementProps>[] {
  return React.Children.toArray(node).flatMap((child) => {
    if (!React.isValidElement<ElementProps>(child)) return [];
    return [child, ...collectElements(child.props.children)];
  });
}

const stashBoxes: GQL.StashBox[] = [
  {
    endpoint: "https://stashbox.example/graphql",
    api_key: "key",
    name: "Example StashBox",
    max_requests_per_minute: 0,
  },
];

function renderModal(
  entityType: StashBoxEntityType,
  onSelectItem: (item?: GQL.StashIdInput) => void
) {
  page.cursor = 0;
  page.effects = [];
  page.children = null;
  const html = renderToStaticMarkup(
    <IntlProvider locale="en" messages={{}} onError={() => {}}>
      <StashBoxIDSearchModal
        entityType={entityType}
        stashBoxes={stashBoxes}
        initialQuery="Test"
        onSelectItem={onSelectItem}
      />
    </IntlProvider>
  );
  return html;
}

describe("StashBoxIDSearchModal keyboard-accessible results (#2528)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    page.state = [];
  });

  it("renders each search result as a native button that selects its Stash ID", async () => {
    const onSelectItem = vi.fn();
    page.performerQuery.mockResolvedValue({
      data: {
        scrapeSinglePerformer: [
          { remote_site_id: "perf-1", name: "Alice One", images: [], tags: [] },
          { remote_site_id: "perf-2", name: "Alice Two", images: [], tags: [] },
        ],
      },
    });

    renderModal("performer", onSelectItem);
    for (const effect of page.effects) effect();
    renderModal("performer", onSelectItem);

    await page.searchButtonOnClick!();
    const html = renderModal("performer", onSelectItem);

    const listItems = collectElements(page.children).filter(
      (el) => el.type === "li"
    );
    expect(listItems).toHaveLength(2);
    for (const li of listItems) {
      expect(li.props.onClick).toBeUndefined();
    }

    const resultButtons = collectElements(page.children).filter(
      (el) =>
        el.type === "button" &&
        el.props.className === "StashBoxIDSearchModal-item"
    );
    expect(resultButtons).toHaveLength(2);
    for (const btn of resultButtons) {
      expect(btn.props.type).toBe("button");
    }

    expect(html).toContain(
      '<li><button type="button" class="StashBoxIDSearchModal-item">'
    );
    expect(html).toContain("Alice One");
    expect(html).toContain("Alice Two");

    resultButtons[1].props.onClick!();
    expect(onSelectItem).toHaveBeenCalledExactlyOnceWith({
      endpoint: "https://stashbox.example/graphql",
      stash_id: "perf-2",
    });
  });
});
