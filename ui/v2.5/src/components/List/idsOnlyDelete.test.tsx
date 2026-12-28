import React, { type ComponentProps } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ChunkedRunDialog } from "./ChunkedRunDialog";
import { FIRST_PATHS, isTypedCount, loadFirstPaths } from "./idsOnlyDelete";
import { ModalComponent } from "../Shared/Modal";
import { DeleteAudiosDialog } from "../Audios/DeleteAudiosDialog";
import { DeleteGalleriesDialog } from "../Galleries/DeleteGalleriesDialog";
import { DeleteImagesDialog } from "../Images/DeleteImagesDialog";
import { DeleteScenesDialog } from "../Scenes/DeleteScenesDialog";
import { DeleteStoriesDialog } from "../Stories/DeleteStoriesDialog";

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  next: 0,
  destroy: vi.fn(),
  destroyPart: vi.fn(),
  evict: vi.fn(),
}));
vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  const hooks = {
    useEffect: () => {},
    useRef: (initial: unknown) => ({ current: initial }),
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
    ["Scenes", "Scenes", "Scene"],
    ["Images", "Images", "Image"],
    ["Gallery", "Galleries", "Gallery"],
    ["Audios", "Audios", "Audio"],
    ["Stories", "Stories", "Story"],
  ];
  return Object.fromEntries(
    types.flatMap(([hook, plural, single]) => [
      [`use${hook}Destroy`, () => [page.destroy]],
      [`mutate${plural}DestroyPart`, page.destroyPart],
      [`evictDeleted${plural}`, page.evict],
      [`query${single}Paths`, vi.fn()],
    ])
  );
});
vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), toast: vi.fn() }),
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: {
      defaults: { deleteFile: false, deleteGenerated: true },
      general: {},
    },
  }),
}));
vi.mock("../Shared/Modal", () => ({ ModalComponent: () => null }));
vi.mock("src/components/Shared/Modal", () => ({ ModalComponent: () => null }));
vi.mock("./ChunkedRunDialog", () => ({ ChunkedRunDialog: () => null }));

type Element = React.ReactElement<Record<string, unknown>>;

function elements(node: React.ReactNode): Element[] {
  return React.Children.toArray(node).flatMap((child) =>
    React.isValidElement<Record<string, unknown>>(child)
      ? [child, ...elements(child.props.children as React.ReactNode)]
      : []
  );
}

describe("the typed count", () => {
  it("takes the number as typed or as shown", () => {
    expect(isTypedCount("12345", 12345)).toBe(true);
    expect(isTypedCount("12,345", 12345)).toBe(true);
    expect(isTypedCount(" 12 345 ", 12345)).toBe(true);
    expect(isTypedCount("12.345", 12345)).toBe(true);
    expect(isTypedCount("1001", 1001)).toBe(true);
    expect(isTypedCount("1,001", 1001)).toBe(true);
    expect(isTypedCount("1 001", 1001)).toBe(true);
    expect(isTypedCount("1\u202f001", 1001)).toBe(true);
    expect(isTypedCount("1'234'567", 1234567)).toBe(true);
  });

  it("refuses separators that aren't between groups of three", () => {
    expect(isTypedCount("10.01", 1001)).toBe(false);
    expect(isTypedCount("1,0,0,1", 1001)).toBe(false);
    expect(isTypedCount("1 00 1", 1001)).toBe(false);
    expect(isTypedCount("100,1", 1001)).toBe(false);
    expect(isTypedCount("1,,001", 1001)).toBe(false);
    expect(isTypedCount(",1001", 1001)).toBe(false);
  });

  it("refuses a wrong number", () => {
    expect(isTypedCount("12344", 12345)).toBe(false);
    expect(isTypedCount("1234", 12345)).toBe(false);
    expect(isTypedCount("123456", 12345)).toBe(false);
    expect(isTypedCount("", 12345)).toBe(false);
    expect(isTypedCount("12345 scenes", 12345)).toBe(false);
    expect(isTypedCount("-12345", 12345)).toBe(false);
  });
});

describe("the first paths", () => {
  const ids = Array.from({ length: 50 }, (_, i) => String(i + 1));

  it("loads only the first items, and lists their files", async () => {
    const load = vi.fn(async (id: string) => [`/media/${id}.mp4`]);
    const first = await loadFirstPaths(ids, load);
    expect(load).toHaveBeenCalledTimes(FIRST_PATHS);
    expect(first.paths).toEqual(
      ids.slice(0, FIRST_PATHS).map((id) => `/media/${id}.mp4`)
    );
    expect(first.listed).toBe(FIRST_PATHS);
  });

  it("stops at ten paths when items have several files", async () => {
    const first = await loadFirstPaths(ids, async (id) => [
      `/a/${id}`,
      `/b/${id}`,
      `/c/${id}`,
    ]);
    expect(first.paths).toHaveLength(FIRST_PATHS);
    // three items whole, and one of the fourth's files
    expect(first.listed).toBe(3);
    expect(first.paths[9]).toBe("/a/4");
  });

  it("counts an item that's gone or has no file as listed", async () => {
    const first = await loadFirstPaths(["1", "2", "3"], async (id) =>
      id === "1" ? undefined : id === "2" ? [] : ["/x"]
    );
    expect(first).toEqual({ paths: ["/x"], listed: 3 });
  });
});

// a selection of more than 1,000 results: their ids only
const ids = Array.from({ length: 1001 }, (_, i) => String(i + 1));
const selected = ids.map((id) => ({ id }));

interface IDialog {
  selected: never[];
  onClose: (applied: boolean) => void;
  idsOnly?: boolean;
}

// name, dialog, singular, plural, the delete-file and generated-files checks
const dialogs: [
  string,
  React.FC<IDialog>,
  string,
  string,
  string,
  string | undefined,
][] = [
  [
    "scenes",
    DeleteScenesDialog as React.FC<IDialog>,
    "scene",
    "scenes",
    "delete-file",
    "delete-generated",
  ],
  [
    "images",
    DeleteImagesDialog as React.FC<IDialog>,
    "image",
    "images",
    "delete-image",
    "delete-image-generated",
  ],
  [
    "galleries",
    DeleteGalleriesDialog as React.FC<IDialog>,
    "gallery",
    "galleries",
    "delete-file",
    "delete-generated",
  ],
  [
    "audio",
    DeleteAudiosDialog as React.FC<IDialog>,
    "audio",
    "audios",
    "delete-file",
    undefined,
  ],
  [
    "stories",
    DeleteStoriesDialog as React.FC<IDialog>,
    "story",
    "stories",
    "delete-file",
    undefined,
  ],
];

beforeEach(() => {
  page.state = [];
  page.next = 0;
  vi.clearAllMocks();
  page.destroyPart.mockResolvedValue({});
  // the images dialog listens for Enter
  vi.stubGlobal("document", {
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  });
});
afterEach(() => vi.unstubAllGlobals());

describe.each(
  dialogs
)("deleting more than 1,000 %s", (_, Dialog, typeName, pluralId, fileCheck, generatedCheck) => {
  const onClose = vi.fn();

  function render() {
    page.next = 0;
    const tree = elements(
      Dialog({ selected: selected as never[], onClose, idsOnly: true })
    );
    // biome-ignore lint/suspicious/noExplicitAny: any component's props
    const find = <C extends React.FC<any>>(type: C) =>
      tree.find((e) => e.type === type)?.props as ComponentProps<C> | undefined;
    const byId = (id: string) =>
      tree.find((e) => e.props.id === id)?.props as
        | { onChange: (e?: unknown) => void }
        | undefined;
    return {
      tree,
      modal: find(ModalComponent),
      run: find(ChunkedRunDialog),
      typeCount: (value: string) =>
        byId("delete-type-count")!.onChange({ currentTarget: { value } }),
      tickDeleteFile: () => byId(fileCheck)!.onChange(),
      tickGenerated: () => byId(generatedCheck!)!.onChange(),
    };
  }

  async function confirmAndDelete(typed = "1,001") {
    render().typeCount(typed);
    await render().modal!.accept!.onClick!();
    return render().run;
  }

  it("says how many it deletes, and waits for the count", () => {
    const { modal } = render();
    expect(modal!.accept!.text).toBe(
      `actions.delete_count ${JSON.stringify({
        count: 1001,
        singularEntity: typeName,
        pluralEntity: pluralId,
      })}`
    );
    expect(modal!.disabled).toBe(true);
  });

  it("refuses a wrong number", async () => {
    const run = await confirmAndDelete("1,000");
    expect(render().modal!.disabled).toBe(true);
    expect(run).toBeUndefined();
    expect(page.destroy).not.toHaveBeenCalled();
    expect(page.destroyPart).not.toHaveBeenCalled();
  });

  it("deletes 100 at a time once the count was typed", async () => {
    render().typeCount("1001");
    expect(render().modal!.disabled).toBe(false);
    const run = await confirmAndDelete();
    expect(run, "the delete is sent in parts").toBeDefined();
    expect(run!.ids).toEqual(ids);
    expect(run!.chunkSize).toBe(100);
    expect(run!.deleting).toBe(true);
    await run!.apply(["1", "2"]);
    expect(page.destroy).not.toHaveBeenCalled();
    expect(page.destroyPart).toHaveBeenCalledWith(
      expect.objectContaining({ ids: ["1", "2"], delete_file: false })
    );
  });

  it("deletes the files when asked to", async () => {
    render().tickDeleteFile();
    const run = await confirmAndDelete();
    await run!.apply(["7"]);
    expect(page.destroyPart).toHaveBeenCalledWith(
      expect.objectContaining({ ids: ["7"], delete_file: true })
    );
  });

  it.runIf(generatedCheck)(
    "deletes the generated files unless unticked",
    async () => {
      const run = await confirmAndDelete();
      await run!.apply(["1"]);
      expect(page.destroyPart).toHaveBeenLastCalledWith(
        expect.objectContaining({ ids: ["1"], delete_generated: true })
      );

      page.state = [];
      render().tickGenerated();
      const kept = await confirmAndDelete();
      await kept!.apply(["2"]);
      expect(page.destroyPart).toHaveBeenLastCalledWith(
        expect.objectContaining({ ids: ["2"], delete_generated: false })
      );
    }
  );

  it("counts an item that's already gone as missing", async () => {
    const run = await confirmAndDelete();
    const missing = new Error(`${typeName} with id 5 not found`);
    expect(run!.isMissing!("5", missing)).toBe(true);
    expect(run!.isMissing!("6", missing)).toBe(false);
  });

  it("drops the deleted items from the cache once, at the end", async () => {
    const run = await confirmAndDelete();
    run!.onDone!({
      total: 1001,
      applied: 1001,
      missing: [],
      failed: [],
      stopped: false,
    });
    expect(page.evict).toHaveBeenCalledTimes(1);
    expect(page.evict).toHaveBeenCalledWith(ids);
  });

  it("is unchanged up to 1,000", () => {
    page.next = 0;
    const tree = elements(
      Dialog({
        selected: [{ id: "1", files: [], visual_files: [] }] as never[],
        onClose,
      })
    );
    const modal = tree.find((e) => e.type === ModalComponent)!
      .props as unknown as ComponentProps<typeof ModalComponent>;
    expect(modal.accept!.text).toBe("actions.delete");
    expect(modal.disabled).toBe(false);
    expect(tree.some((e) => e.props.id === "delete-type-count")).toBe(false);
  });
});

describe("the count in the messages", () => {
  it("names one item in the singular", async () => {
    const { createIntl } =
      await vi.importActual<typeof import("react-intl")>("react-intl");
    const { default: messages } = await import("src/locales/en-GB.json");
    const { default: flattenMessages } = await import(
      "src/utils/flattenMessages"
    );
    const intl = createIntl({
      locale: "en-GB",
      messages: flattenMessages(messages),
    });
    const say = (id: string, count: number) =>
      intl.formatMessage(
        { id },
        { count, singularEntity: "scene", pluralEntity: "scenes", size: 100 }
      );
    expect(say("actions.delete_count", 1)).toBe("Delete 1 scene");
    expect(say("actions.delete_count", 1001)).toBe("Delete 1,001 scenes");
    expect(say("dialogs.delete_ids_only_more", 1)).toBe(
      "…and the files of 1 more scene."
    );
    expect(say("dialogs.delete_ids_only_more", 2)).toBe(
      "…and the files of 2 more scenes."
    );
    expect(say("dialogs.delete_ids_only", 1)).toMatch(/^This deletes 1 scene,/);
  });
});
