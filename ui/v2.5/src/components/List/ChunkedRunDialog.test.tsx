import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { describe, expect, it } from "vitest";
import messages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";
import { ChunkedRunSummary } from "./ChunkedRunDialog";
import { IChunkResult } from "./chunkRunner";

function summary(result: IChunkResult) {
  return renderToStaticMarkup(
    <IntlProvider locale="en-GB" messages={flattenMessages(messages)}>
      <ChunkedRunSummary result={result} pluralEntity="scenes" />
    </IntlProvider>
  );
}

describe("the end of a run in parts", () => {
  it("says what was applied, skipped and failed", () => {
    const html = summary({
      total: 12345,
      applied: 12340,
      missing: ["3", "4", "5"],
      failed: [
        { id: "8", error: "locked" },
        { id: "9", error: "bad" },
      ],
      stopped: false,
    });
    expect(html).toContain("Applied to 12,340 of 12,345 scenes.");
    expect(html).toContain("3 items no longer exist and were skipped.");
    expect(html).toContain("2 items failed:");
    expect(html).toContain("ID 8: locked");
    expect(html).not.toContain("Stopped");
  });

  it("says where a stopped run ended", () => {
    const html = summary({
      total: 12345,
      applied: 4500,
      missing: [],
      failed: [],
      stopped: true,
    });
    expect(html).toContain("Applied to 4,500 of 12,345 scenes.");
    expect(html).toContain("Stopped. The rest were not changed.");
  });

  it("gives the error that ended a run", () => {
    const html = summary({
      total: 12345,
      applied: 0,
      missing: [],
      failed: [],
      stopped: true,
      error: "Failed to fetch",
    });
    expect(html).toContain("Stopped after an error");
    expect(html).toContain("Failed to fetch");
  });

  it("doesn't say a part the server didn't answer for was left unchanged", () => {
    const html = summary({
      total: 12345,
      applied: 3000,
      missing: [],
      failed: [],
      stopped: true,
      error: "Failed to fetch",
      unanswered: 500,
    });
    expect(html).toContain("The last 500 items sent may have been changed");
    expect(html).toContain("Failed to fetch");
  });
});
