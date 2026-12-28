import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import type { ComponentProps, ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { TagSelect } from "src/components/Tags/TagSelect";
import { PerformerPopoverButton } from "src/components/Shared/PerformerPopoverButton";
import { ScenePerformerCredits } from "./ScenePerformerCredits";

const page = vi.hoisted(() => ({
  open: [] as string[],
  tagSelect: undefined as undefined | ComponentProps<typeof TagSelect>,
}));

// the first state of the rows is which of them are open
vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  let calls = 0;
  return {
    ...react,
    useState: (initial: unknown) => {
      if (calls++ % 2 === 0) return [page.open, vi.fn()];
      return [initial, vi.fn()];
    },
  };
});
vi.mock("src/core/generated-graphql", async (original) => ({
  ...(await original<typeof import("src/core/generated-graphql")>()),
  useScenePerformerRolesQuery: () => ({
    data: { scenePerformerRoles: ["Lead", "Extra"] },
  }),
}));
vi.mock("src/components/Tags/TagSelect", () => ({
  TagSelect: (props: ComponentProps<typeof TagSelect>) => {
    page.tagSelect = props;
    return null;
  },
}));
vi.mock("src/components/Shared/Icon", () => ({ Icon: () => null }));
vi.mock("src/components/Shared/HoverPopover", () => ({
  HoverPopover: ({ content }: { content: ReactNode }) => <div>{content}</div>,
}));
vi.mock("src/components/Shared/TagLink", () => ({
  PerformerLink: ({ performer }: { performer: { name: string } }) => (
    <span>{performer.name}</span>
  ),
}));
vi.mock("react-router-dom", () => ({
  Link: ({ children }: { children: ReactNode }) => <a href="/">{children}</a>,
}));

const messages = {
  "performer_credit.as": "as {name}",
  "performer_credit.credited_as": "Credited as",
  "performer_credit.edit": "Credit of {name}",
  "performer_credit.main": "Main role",
  "performer_credit.main_role": "main role",
  "performer_credit.role": "Role",
  "performer_credit.tags": "Tags for this performer",
};

function render(node: ReactNode) {
  return renderToStaticMarkup(
    <IntlProvider locale="en-GB" messages={messages} onError={() => {}}>
      {node}
    </IntlProvider>
  );
}

const jane = {
  id: "1",
  name: "Jane Doe",
  alias_list: ["Jane", "JD"],
} as ComponentProps<typeof ScenePerformerCredits>["performers"][number];
const credits = {
  "1": { credited_as: "Jane", role: "Lead", main: true, tag_ids: ["9"] },
};
const tag = { id: "9", name: "Blonde" } as ComponentProps<
  typeof ScenePerformerCredits
>["initialTags"][number];

beforeEach(() => {
  page.open = [];
  page.tagSelect = undefined;
});

describe("scene edit performer credit rows", () => {
  it("shows a closed row with what the performer was in the scene", () => {
    const html = render(
      <ScenePerformerCredits
        performers={[jane]}
        credits={credits}
        initialTags={[tag]}
        onChange={vi.fn()}
      />
    );
    expect(html).toContain('aria-expanded="false"');
    expect(html).toContain('aria-label="Credit of Jane Doe"');
    expect(html).toContain("as Jane · Lead · main role · Blonde");
    expect(html).not.toContain("<input");
  });

  it("is not shown without performers", () => {
    const html = render(
      <ScenePerformerCredits
        performers={[]}
        credits={{}}
        initialTags={[]}
        onChange={vi.fn()}
      />
    );
    expect(html).toBe("");
  });

  it("opens to the fields, offering the aliases and the roles in use", () => {
    page.open = ["1"];
    const onChange = vi.fn();
    const html = render(
      <ScenePerformerCredits
        performers={[jane]}
        credits={credits}
        initialTags={[tag]}
        onChange={onChange}
      />
    );
    expect(html).toContain('aria-expanded="true"');
    expect(html).toContain('value="Jane"');
    expect(html).toContain('placeholder="Jane Doe"');
    expect(html).toContain('<option value="JD">');
    expect(html).toContain('<option value="Extra">');
    expect(html).toContain("checked");
    expect(page.tagSelect?.values).toEqual([tag]);

    // picking no tags and clearing the rest removes the credit
    page.tagSelect!.onSelect!([]);
    expect(onChange).toHaveBeenLastCalledWith({
      "1": { credited_as: "Jane", role: "Lead", main: true, tag_ids: [] },
    });
  });
});

describe("scene card performers", () => {
  it("say the name each performer was credited under", () => {
    const html = render(
      <PerformerPopoverButton
        performers={[
          { id: "1", name: "Jane Doe" },
          { id: "2", name: "John Roe" },
        ]}
        credits={[
          { performer: { id: "1" }, credited_as: "Jane" },
          { performer: { id: "2" }, credited_as: "John Roe" },
        ]}
      />
    );
    expect(html).toContain(">as Jane<");
    expect(html).not.toContain("as John");
  });
});
