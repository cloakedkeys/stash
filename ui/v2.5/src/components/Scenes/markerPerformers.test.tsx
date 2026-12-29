import { print } from "graphql";
import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import * as GQL from "src/core/generated-graphql";
import messages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";
import { PrimaryTags } from "./SceneDetails/PrimaryTags";
import { SceneMarkerCard } from "./SceneMarkerCard";
import { putPerformersFirst } from "../Performers/PerformerSelect";

vi.mock("src/core/createClient", () => ({ createClient: () => ({}) }));
// the preview needs a browser
vi.mock("./SceneCard", () => ({ ScenePreview: () => null }));
vi.mock("src/hooks/Config", () => ({
  useConfigurationContext: () => ({
    configuration: { interface: {}, ui: {} },
  }),
}));
// the rating and O-count need the server
vi.mock("./SceneMarkerUserData", () => ({ SceneMarkerUserData: () => null }));

const marker = {
  __typename: "SceneMarker",
  id: "1",
  title: "A marker",
  seconds: 10,
  end_seconds: null,
  stream: "",
  preview: "",
  screenshot: "",
  scene: {
    id: "2",
    title: "A scene",
    files: [],
    paths: { stream: "" },
    performers: [{ id: "3", name: "In the scene", image_path: null }],
  },
  primary_tag: { id: "4", name: "Primary" },
  tags: [],
  performers: [{ id: "5", name: "In the marker", disambiguation: null }],
} as unknown as GQL.SceneMarkerDataFragment;

function render(node: React.ReactNode) {
  return renderToStaticMarkup(
    <IntlProvider locale="en-GB" messages={flattenMessages(messages)}>
      <MemoryRouter>{node}</MemoryRouter>
    </IntlProvider>
  );
}

// the link of a performer chip filters the markers on their own performers
const markerPerformerLink =
  /href="\/scenes\/markers\?[^"]*marker_performers[^"]*"/;

describe("marker performers (DF-5)", () => {
  it("shows the marker's performers in the scene's markers tab", () => {
    const html = render(
      <PrimaryTags
        sceneMarkers={[marker]}
        onClickMarker={() => {}}
        onLoopMarker={() => {}}
      />
    );
    expect(html).toContain("In the marker");
    expect(html).toMatch(markerPerformerLink);
  });

  it("shows the marker's performers on its card", () => {
    const html = render(<SceneMarkerCard marker={marker} />);
    expect(html).toContain("scene-marker-card__performers");
    expect(html).toContain("In the marker");
    expect(html).toMatch(markerPerformerLink);
  });

  it("leaves the card as before for a marker with no performers", () => {
    const html = render(
      <SceneMarkerCard marker={{ ...marker, performers: [] }} />
    );
    expect(html).not.toContain("scene-marker-card__performers");
  });

  it("keeps SceneMarkerUpdate free of performer_ids for plugin callers and adds UpdateSceneMarker", () => {
    const legacyUpdate = print(GQL.SceneMarkerUpdateDocument);
    const [legacyHeader] = legacyUpdate.split("...SceneMarkerData");
    expect(legacyHeader).not.toContain("performer_ids");

    const inputUpdate = print(GQL.UpdateSceneMarkerDocument);
    expect(inputUpdate).toContain(
      "mutation UpdateSceneMarker($input: SceneMarkerUpdateInput!)"
    );
    expect(inputUpdate).toContain("sceneMarkerUpdate(input: $input)");
  });
});

describe("putPerformersFirst", () => {
  const p = (id: string, name: string, alias_list: string[] = []) => ({
    id,
    name,
    alias_list,
    image_path: null,
    birthdate: null,
    death_date: null,
  });
  const scene = [p("1", "Alice"), p("2", "Bea", ["Bee"])];
  const found = [p("3", "Ann"), p("1", "Alice"), p("4", "Cara")];

  it("lists the scene's performers first, without repeating them", () => {
    expect(putPerformersFirst("", scene, found).map((x) => x.id)).toEqual([
      "1",
      "2",
      "3",
      "4",
    ]);
  });

  it("lists only the scene's performers that match, by name or alias", () => {
    expect(putPerformersFirst("al", scene, found).map((x) => x.id)).toEqual([
      "1",
      "3",
      "4",
    ]);
    expect(putPerformersFirst("bee", scene, []).map((x) => x.id)).toEqual([
      "2",
    ]);
    expect(putPerformersFirst("zed", scene, found)).toBe(found);
  });
});
