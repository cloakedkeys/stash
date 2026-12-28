import React, { type ComponentProps } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { ModalComponent } from "../Shared/Modal";
import { ChunkedRunDialog } from "./ChunkedRunDialog";

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  refs: [] as { current: unknown }[],
  next: 0,
  nextRef: 0,
  effects: [] as (() => unknown)[],
}));
vi.mock("react", async (importOriginal) => ({
  ...(await importOriginal<typeof import("react")>()),
  useEffect: (effect: () => unknown) => {
    page.effects.push(effect);
  },
  useRef: (initial: unknown) => {
    const index = page.nextRef++;
    if (!(index in page.refs)) page.refs[index] = { current: initial };
    return page.refs[index];
  },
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
  useIntl: () => ({ formatMessage: ({ id }: { id: string }) => id }),
  FormattedMessage: () => null,
}));
vi.mock("../Shared/Modal", () => ({ ModalComponent: () => null }));

const onClose = vi.fn();
const apply = vi.fn(async () => {});

function render() {
  page.next = 0;
  page.nextRef = 0;
  const element = ChunkedRunDialog({
    header: "Edit",
    ids: ["1", "2", "3"],
    apply,
    chunkSize: 2,
    pluralEntity: "scenes",
    onClose,
  }) as React.ReactElement<ComponentProps<typeof ModalComponent>>;
  expect(element.type).toBe(ModalComponent);
  return element.props;
}

beforeEach(() => {
  page.state = [];
  page.refs = [];
  page.effects = [];
  vi.clearAllMocks();
});

it("closes by Esc once the run has ended, as by Close", async () => {
  // while it runs, Esc does nothing and Close can't be used
  const running = render();
  expect(running.onHide).toBeUndefined();
  expect(running.disabled).toBe(true);

  page.effects[0]();
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(apply).toHaveBeenCalledTimes(2);

  const ended = render();
  expect(ended.disabled).toBe(false);
  ended.onHide!();
  expect(onClose).toHaveBeenCalledExactlyOnceWith(true);
  ended.accept!.onClick!();
  expect(onClose).toHaveBeenLastCalledWith(true);
});
