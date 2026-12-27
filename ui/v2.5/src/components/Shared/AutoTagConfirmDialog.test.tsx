import type { ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { beforeEach, expect, it, vi } from "vitest";
import { AutoTagConfirmDialog } from "./AutoTagConfirmDialog";
import { DetailsEditNavbar } from "./DetailsEditNavbar";

const state = vi.hoisted(() => ({
  disabled: false,
  trigger: [] as unknown[],
}));
vi.mock("src/core/StashService", () => ({
  useConfigureUISetting: () => [vi.fn()],
}));
vi.mock("src/components/Settings/context", async () => {
  const { createContext } = await import("react");
  return { SettingStateContext: createContext(null) };
});
vi.mock("src/hooks/Toast", () => ({ useToast: () => ({}) }));
vi.mock("src/hooks/CurrentUser", () => ({
  useCanModify: () => true,
  useCanAdminister: () => true,
}));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: { ui: { disableAutoTagWarning: state.disabled } },
  }),
}));
vi.mock("src/hooks/useAutoTagTrigger", () => ({
  useAutoTagTrigger: (_run: unknown, _open: unknown, override: unknown) => {
    state.trigger.push(override);
    return vi.fn();
  },
}));
vi.mock("./ImageInput", () => ({ ImageInput: () => null }));
vi.mock("./Modal", () => ({
  ModalComponent: ({ children }: { children: ReactNode }) => <>{children}</>,
  useEscapeToCancel: () => ({}),
}));

const render = (node: ReactNode) =>
  renderToStaticMarkup(
    <IntlProvider locale="en" onError={() => undefined}>
      {node}
    </IntlProvider>
  );

beforeEach(() => {
  state.trigger = [];
});

it.each([
  [false, true],
  [true, false],
])("keeps the options if the warning is off (%s)", (disabled, warning) => {
  state.disabled = disabled;
  const html = render(
    <AutoTagConfirmDialog show onConfirm={vi.fn()} onCancel={vi.fn()}>
      <i>options</i>
    </AutoTagConfirmDialog>
  );
  expect(html).toContain("<i>options</i>");
  expect(html.includes("config.tasks.auto_tag_warning")).toBe(warning);
  expect(html.includes("auto-tag-dont-show-again")).toBe(warning);
});

it("always opens the dialog if there are options", () => {
  const props = {
    isNew: false,
    isEditing: false,
    onToggleEdit: vi.fn(),
    onSave: vi.fn(),
    onDelete: vi.fn(),
    onImageChange: vi.fn(),
    onAutoTag: vi.fn(),
  };
  render(<DetailsEditNavbar {...props} />);
  render(<DetailsEditNavbar {...props} autoTagOptions={<i />} />);
  // undefined follows the setting
  expect([...new Set(state.trigger)]).toEqual([undefined, false]);
});
