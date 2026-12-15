import { renderToStaticMarkup } from "react-dom/server";
import { MemoryRouter } from "react-router-dom";
import { expect, it, vi } from "vitest";
import { StudioOverlay } from "./StudioOverlay";

vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: { interface: { showStudioAsText: false } },
  }),
}));

function renderOverlay(image_path?: string) {
  return renderToStaticMarkup(
    <MemoryRouter>
      <StudioOverlay studio={{ id: "7", name: "X".repeat(100), image_path }} />
    </MemoryRouter>
  );
}

it("truncates long studio labels within the overlay and keeps the full name", () => {
  const html = renderOverlay();
  expect(html).toContain("mw-100");
  expect(html).toContain("text-truncate");
  expect(html).toContain(`title="${"X".repeat(100)}"`);
  expect(html).toContain('href="/studios/7"');
});

it("keeps logo links free of text clipping", () => {
  const html = renderOverlay("https://example.org/logo.png");
  expect(html).toContain("image-thumbnail");
  expect(html).not.toContain("text-truncate");
});
