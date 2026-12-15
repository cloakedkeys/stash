import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { JobTable } from "./JobTable";

const job = vi.hoisted(() => ({
  id: "1",
  status: "RUNNING",
  progress: 0,
  description: "Scanning",
}));

// Server rendering doesn't run the effect that fills the queue.
vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return {
    ...react,
    useState: (initial: unknown) =>
      react.useState(Array.isArray(initial) ? [job] : initial),
  };
});
vi.mock("src/core/generated-graphql", () => ({
  JobStatus: { Running: "RUNNING" },
}));
vi.mock("src/core/StashService", () => ({
  useJobQueue: () => ({}),
  useJobsSubscribe: () => ({}),
}));
vi.mock("src/components/Shared/Icon", () => ({ Icon: () => null }));
vi.mock("react-intl", () => ({ useIntl: () => ({}) }));

it.each([0, 1, 9, 100])("shows %i%% outside the clipped fill", (percent) => {
  job.progress = percent / 100;
  const html = renderToStaticMarkup(<JobTable />);
  const fill = html.match(/<div[^>]*role="progressbar"[^>]*>.*?<\/div>/)?.[0];
  expect(fill).toContain(`aria-valuenow="${percent}"`);
  expect(html.replace(fill ?? "", "")).toContain(`>${percent}%<`);
});
