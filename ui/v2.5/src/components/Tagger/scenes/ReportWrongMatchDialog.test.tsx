import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import type { ReactNode } from "react";
import { beforeEach, expect, it, vi } from "vitest";
import { ReportWrongMatchDialog } from "./RejectedMatches";

interface ICheck {
  id: string;
  checked: boolean;
  onChange: (e: { currentTarget: { checked: boolean } }) => void;
}

const page = vi.hoisted(() => ({
  state: [] as unknown[],
  next: 0,
  checks: [] as ICheck[],
  accept: undefined as undefined | (() => void),
}));
vi.mock("react", async (original) => ({
  ...(await original<typeof import("react")>()),
  useState: (initial: unknown) => {
    const index = page.next++;
    if (!(index in page.state)) page.state[index] = initial;
    return [
      page.state[index],
      (value: unknown) => {
        page.state[index] = value;
      },
    ];
  },
}));
vi.mock("react-bootstrap", async (original) => {
  const rb = await original<typeof import("react-bootstrap")>();
  const Check = (props: ICheck) => {
    page.checks.push(props);
    return <input type="checkbox" readOnly checked={props.checked} />;
  };
  return { ...rb, Form: Object.assign({}, rb.Form, { Check }) };
});
vi.mock("src/components/Shared/Modal", () => ({
  ModalComponent: (props: {
    accept: { onClick: () => void };
    children: ReactNode;
  }) => {
    page.accept = props.accept.onClick;
    return <div>{props.children}</div>;
  },
}));

vi.mock("src/core/StashService", () => ({}));
vi.mock("src/core/generated-graphql", () => ({}));
vi.mock("src/hooks/Toast", () => ({}));
vi.mock("src/hooks/Config", () => ({}));
vi.mock("src/components/Shared/StashID", () => ({}));
vi.mock("../context", () => ({}));

const fingerprints = [{ algorithm: "OSHASH", hash: "abc123", duration: 61 }];
const onConfirm = vi.fn();

function render() {
  page.next = 0;
  page.checks = [];
  return renderToStaticMarkup(
    <IntlProvider locale="en" onError={() => {}}>
      <ReportWrongMatchDialog
        name="Test box"
        fingerprints={fingerprints}
        onCancel={() => {}}
        onConfirm={onConfirm}
      />
    </IntlProvider>
  );
}

function check(id: string) {
  const c = page.checks.find((x) => x.id === id);
  if (!c) throw new Error(`no ${id}`);
  return c;
}

beforeEach(() => {
  page.state = [];
  onConfirm.mockReset();
});

it("shows what would be sent, and reports nothing unless ticked", () => {
  const html = render();
  expect(html).toContain("abc123");
  expect(html).toContain("OSHASH");
  expect(check("report-wrong-match").checked).toBe(false);
  expect(check("report-wrong-match-remember").checked).toBe(false);
  page.accept?.();
  expect(onConfirm).toHaveBeenCalledWith(false, false);
});

it("reports and remembers when both are ticked", () => {
  render();
  check("report-wrong-match").onChange({ currentTarget: { checked: true } });
  check("report-wrong-match-remember").onChange({
    currentTarget: { checked: true },
  });
  render();
  expect(check("report-wrong-match").checked).toBe(true);
  page.accept?.();
  expect(onConfirm).toHaveBeenCalledWith(true, true);
});
