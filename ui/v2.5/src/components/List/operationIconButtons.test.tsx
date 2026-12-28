import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { faPlay } from "@fortawesome/free-solid-svg-icons";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  IListFilterOperation,
  ListOperationButtons,
  ListOperations,
} from "./ListOperationButtons";

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));

const reason = "Too many items to play at once";

function operations(disabledReason?: string): IListFilterOperation[] {
  return [
    { text: "Play selected", icon: faPlay, onClick: vi.fn(), disabledReason },
    { text: "Play random", onClick: vi.fn(), disabledReason },
  ];
}

// the icon button of the toolbar, by its name
function iconButton(html: string) {
  const button = html.match(/<button[^>]*aria-label="Play selected"[^>]*>/);
  expect(button).not.toBeNull();
  return button![0];
}

const toolbars = {
  ListOperations: (ops: IListFilterOperation[]) => (
    <ListOperations items={1} hasSelection operations={ops} />
  ),
  ListOperationButtons: (ops: IListFilterOperation[]) => (
    <ListOperationButtons itemsSelected otherOperations={ops} />
  ),
};

describe.each(Object.entries(toolbars))("%s icon buttons", (_, toolbar) => {
  // the menu goes to document.body, which isn't there without a browser
  beforeEach(() => vi.stubGlobal("document", { body: undefined }));
  afterEach(() => vi.unstubAllGlobals());

  function render(ops: IListFilterOperation[]) {
    return renderToStaticMarkup(
      <IntlProvider locale="en" onError={() => {}}>
        {toolbar(ops)}
      </IntlProvider>
    );
  }

  it("are greyed out with the reason they can't be used", () => {
    const button = iconButton(render(operations(reason)));
    expect(button).toContain('aria-disabled="true"');
    expect(button).toContain(`title="${reason}"`);
    expect(button).toContain("disabled-with-reason");
  });

  it("look normal and are named by their text otherwise", () => {
    const button = iconButton(render(operations()));
    expect(button).not.toContain('aria-disabled="true"');
    expect(button).toContain('title="Play selected"');
    expect(button).not.toContain("disabled-with-reason");
  });
});
