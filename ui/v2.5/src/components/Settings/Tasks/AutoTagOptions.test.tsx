import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, expect, it, vi } from "vitest";
import type { AutoTagMetadataInput } from "src/core/generated-graphql";
import { AutoTagOptions, aliasesByDefault } from "./AutoTagOptions";

const state = vi.hoisted(() => ({
  settings: [] as {
    id: string;
    checked: boolean;
    disabled?: boolean;
    headingID: string;
    subHeadingID?: string;
    onChange: (v: boolean) => void;
  }[],
}));
vi.mock("../Inputs", () => ({
  BooleanSetting: (props: (typeof state.settings)[number]) => {
    state.settings.push(props);
    return (
      <input type="checkbox" id={props.id} checked={props.checked} readOnly />
    );
  },
}));
beforeEach(() => {
  state.settings = [];
});

it.each([
  undefined,
  false,
  true,
])("shows the saved longest match option (%s), defaulting to off", (saved) => {
  renderToStaticMarkup(
    <AutoTagOptions
      options={{ longest_match_only: saved }}
      setOptions={vi.fn()}
    />
  );
  const checkbox = state.settings.find(
    (s) => s.id === "autotag-longest-match-only"
  );
  expect(checkbox?.checked).toBe(saved ?? false);
  expect(checkbox?.headingID).toBe(
    "config.tasks.auto_tag.longest_match_only.heading"
  );
  expect(checkbox?.subHeadingID).toBe(
    "config.tasks.auto_tag.longest_match_only.description"
  );
});

it("passes the toggled option with the other defaults for saving and running", () => {
  const options: AutoTagMetadataInput = {
    performers: ["*"],
    studios: [],
    tags: ["*"],
    longest_match_only: false,
  };
  const setOptions = vi.fn();
  renderToStaticMarkup(
    <AutoTagOptions options={options} setOptions={setOptions} />
  );
  state.settings
    .find((s) => s.id === "autotag-longest-match-only")
    ?.onChange(true);
  expect(setOptions).toHaveBeenCalledWith({
    ...options,
    longest_match_only: true,
  });
});

it("shows that aliases always use the longest match", () => {
  renderToStaticMarkup(
    <AutoTagOptions
      options={{ longest_match_only: false, use_performer_aliases: true }}
      setOptions={vi.fn()}
    />
  );
  const longest = state.settings.find(
    (s) => s.id === "autotag-longest-match-only"
  );
  expect(longest?.checked).toBe(true);
  expect(longest?.disabled).toBe(true);
});

it("keeps the longest match choice when aliases are toggled", () => {
  const options: AutoTagMetadataInput = { longest_match_only: false };
  const setOptions = vi.fn();
  renderToStaticMarkup(
    <AutoTagOptions options={options} setOptions={setOptions} />
  );
  const aliases = state.settings.find(
    (s) => s.id === "autotag-use-performer-aliases"
  );
  expect(aliases?.checked).toBe(false);
  aliases?.onChange(true);
  expect(setOptions).toHaveBeenCalledWith({
    longest_match_only: false,
    use_performer_aliases: true,
  });
});

it.each([
  [undefined, undefined, false],
  [undefined, true, true],
  [true, undefined, true],
  [true, false, true],
  [false, true, false],
])("uses the choice of the settings page (%s) before the server's (%s)", (ui, server, want) => {
  const options = (use_performer_aliases?: boolean) =>
    use_performer_aliases === undefined ? undefined : { use_performer_aliases };
  expect(
    aliasesByDefault({
      ui: { taskDefaults: { autoTag: options(ui) } },
      defaults: { autoTag: options(server) },
    } as unknown as Parameters<typeof aliasesByDefault>[0])
  ).toBe(want);
});
