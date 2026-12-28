import React, { type ComponentProps } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { ChunkedRunDialog } from "../List/ChunkedRunDialog";
import { BulkUpdateTextInput } from "../Shared/BulkUpdate";
import { ModalComponent } from "../Shared/Modal";
import { BulkUpdateRating } from "../List/idsOnlyEdit";
import { EditScenesDialog } from "./EditScenesDialog";

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  next: 0,
  update: vi.fn(),
  updateIDs: vi.fn(),
  evict: vi.fn(),
}));
vi.mock("react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react")>()),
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
}));
vi.mock("react-intl", () => ({
  useIntl: () => ({
    formatMessage: ({ id }: { id: string }, values?: object) =>
      values ? `${id} ${JSON.stringify(values)}` : id,
  }),
}));
vi.mock("src/core/StashService", () => ({
  useBulkSceneUpdate: () => [page.update],
  mutateBulkSceneUpdateIDs: page.updateIDs,
  evictUpdatedScenes: page.evict,
}));
vi.mock("src/hooks/Toast", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), toast: vi.fn() }),
}));
vi.mock("src/hooks/CurrentUser", () => ({ useIsAdmin: () => true }));
vi.mock("../Shared/Select", () => ({ StudioSelect: () => null }));
vi.mock("../Shared/Modal", () => ({ ModalComponent: () => null }));
vi.mock("../Shared/MultiSet", () => ({ MultiSet: () => null }));
vi.mock("../Shared/Rating/RatingSystem", () => ({ RatingSystem: () => null }));
vi.mock("../Shared/IndeterminateCheckbox", () => ({
  IndeterminateCheckbox: () => null,
}));
vi.mock("../Shared/BulkUpdate", () => ({
  BulkUpdateFormGroup: () => null,
  BulkUpdateTextInput: () => null,
}));
vi.mock("../Shared/DateInput", () => ({ BulkUpdateDateInput: () => null }));
vi.mock("src/utils/yup", () => ({ getDateError: () => undefined }));
vi.mock("../List/ChunkedRunDialog", () => ({ ChunkedRunDialog: () => null }));

type Element = React.ReactElement<{
  children?: React.ReactNode;
  name?: string;
}>;

function elements(node: React.ReactNode): Element[] {
  return React.Children.toArray(node).flatMap((child) =>
    React.isValidElement<{ children?: React.ReactNode; name?: string }>(child)
      ? [child, ...elements(child.props.children)]
      : []
  );
}

// a selection of more than 1,000 results: their ids only
const ids = Array.from({ length: 1001 }, (_, i) => String(i + 1));
const selected = ids.map((id) => ({
  id,
})) as unknown as GQL.SlimSceneDataFragment[];

const onClose = vi.fn();

function render() {
  page.next = 0;
  const tree = elements(EditScenesDialog({ selected, onClose, idsOnly: true }));
  const field = (name: string) =>
    elements(tree.find((e) => e.props.name === name)!.props.children);
  const run = tree.find((e) => e.type === ChunkedRunDialog);
  return {
    tree,
    run: run?.props as ComponentProps<typeof ChunkedRunDialog> | undefined,
    modal: tree.find((e) => e.type === ModalComponent)?.props as
      | ComponentProps<typeof ModalComponent>
      | undefined,
    get details() {
      return field("details").find((e) => e.type === BulkUpdateTextInput)!
        .props as ComponentProps<typeof BulkUpdateTextInput>;
    },
    get rating() {
      return field("rating").find((e) => e.type === BulkUpdateRating)!
        .props as ComponentProps<typeof BulkUpdateRating>;
    },
  };
}

async function apply() {
  await render().modal!.accept!.onClick!();
  const run = render().run;
  expect(run, "the edit is applied in parts").toBeDefined();
  return run!;
}

beforeEach(() => {
  page.state = [];
  page.next = 0;
  vi.clearAllMocks();
  page.updateIDs.mockResolvedValue({});
  vi.stubGlobal("document", { body: {} });
});
afterEach(() => vi.unstubAllGlobals());

describe("editing more than 1,000 scenes", () => {
  it("says the values aren't shown, and how many it applies to", () => {
    const { modal } = render();
    expect(modal!.accept!.text).toBe(
      'actions.apply_to_count {"count":1001,"entity":"scenes"}'
    );
    const note = 'dialogs.bulk_edit_ids_only {"count":1001,"entity":"scenes"}';
    expect(
      render().tree.some((e) => [e.props.children].flat().includes(note))
    ).toBe(true);
  });

  it("sends only the fields that were changed, to all the ids", async () => {
    render().details.valueChanged("new details");
    const run = await apply();
    expect(run.ids).toEqual(ids);
    expect(page.update).not.toHaveBeenCalled();

    await run.apply(["1", "2"]);
    const [input] = page.updateIDs.mock.calls[0];
    expect(input.ids).toEqual(["1", "2"]);
    expect(input.details).toBe("new details");
    for (const unchanged of [
      "rating100",
      "favorite",
      "organized",
      "code",
      "date",
      "studio_id",
    ]) {
      expect(input[unchanged], unchanged).toBeUndefined();
    }
    expect(input.tag_ids).toEqual({ mode: GQL.BulkUpdateIdMode.Add });
  });

  it("sends a rating that was set", async () => {
    render().rating.onSetRating(60);
    const run = await apply();
    await run.apply(["1"]);
    expect(page.updateIDs.mock.calls[0][0].rating100).toBe(60);
  });

  it("removes the rating when it was cleared", async () => {
    render().rating.onSetRating(60);
    render().rating.onSetRating(undefined);
    const run = await apply();
    await run.apply(["1"]);
    expect(page.updateIDs.mock.calls[0][0].rating100).toBeNull();
  });

  it("drops the cached scenes once the run has ended", async () => {
    const run = await apply();
    run.onDone!({
      total: 1001,
      applied: 1001,
      missing: [],
      failed: [],
      stopped: false,
    });
    expect(page.evict).toHaveBeenCalledWith(ids);
  });
});
