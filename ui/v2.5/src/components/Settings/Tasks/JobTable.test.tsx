import { renderToStaticMarkup } from "react-dom/server";
import { expect, it, vi } from "vitest";
import { JobStatus } from "src/core/generated-graphql";
import { Task } from "./JobTable";

vi.mock("src/core/StashService", () => ({}));
vi.mock("src/components/Shared/Icon", () => ({ Icon: () => null }));

it.each([
  0, 1, 9, 100,
])("shows %i%% outside the clipped fill and announces it once", (percent) => {
  const job = {
    id: "1",
    status: JobStatus.Running,
    progress: percent / 100,
    description: "Scanning",
  };
  const html = renderToStaticMarkup(<Task job={job} />);
  const fill = html.match(/<div[^>]*role="progressbar"[^>]*>.*?<\/div>/)?.[0];
  expect(fill).toContain(`aria-valuenow="${percent}"`);
  const label = html
    .replace(fill ?? "", "")
    .match(/<span[^>]*>\d+%<\/span>/)?.[0];
  expect(label).toContain(`>${percent}%<`);
  expect(label).toContain('aria-hidden="true"');
});

it("announces whole percents", () => {
  const job = {
    id: "1",
    status: JobStatus.Running,
    progress: 0.123456,
    description: "Scanning",
  };
  const html = renderToStaticMarkup(<Task job={job} />);
  expect(html).toContain('aria-valuenow="12"');
  expect(html).toContain(">12%<");
});
