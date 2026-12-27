import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { expect, it, vi } from "vitest";
import { TroubleshootingModeOverlay } from "./TroubleshootingModeOverlay";

const mode = vi.hoisted(() => ({ isActive: true, isOverridden: false }));

vi.mock("./useTroubleshootingMode", () => ({
  useTroubleshootingMode: () => ({ ...mode, isLoading: false }),
}));

function render(isActive: boolean, isOverridden: boolean) {
  Object.assign(mode, { isActive, isOverridden });
  return renderToStaticMarkup(
    <IntlProvider
      locale="en"
      onError={() => {}}
      messages={{
        "config.ui.troubleshooting_mode.exit": "Exit",
        "config.ui.troubleshooting_mode.exit_overridden": "Restart to exit",
      }}
    >
      <TroubleshootingModeOverlay />
    </IntlProvider>
  );
}

it("has an exit button if it was turned on in the settings", () => {
  const html = render(true, false);
  expect(html).toMatch(/<button[^>]*>Exit<\/button>/);
  expect(html).not.toContain("Restart to exit");
});

it("says how to exit if it was turned on when starting stash", () => {
  const html = render(true, true);
  expect(html).toContain("Restart to exit");
  expect(html).not.toContain("<button");
});

it("shows nothing if it's off", () => {
  expect(render(false, false)).toBe("");
});
