import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { Sidebar } from "./Sidebar";

describe("filter sidebar", () => {
  function render(hide: boolean) {
    return renderToStaticMarkup(
      <Sidebar hide={hide}>
        <input type="search" />
      </Sidebar>
    );
  }

  it("keeps the controls mounted but out of the tab order when closed", () => {
    const closed = render(true);
    expect(closed).toContain("<input");
    expect(closed).toContain(' inert=""');
  });

  it("allows focus when open", () => {
    const open = render(false);
    expect(open).toContain("<input");
    expect(open).not.toContain("inert");
  });
});
