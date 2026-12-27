import { parse, print, validate, buildSchema } from "graphql";
import { readdirSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { expect, it } from "vitest";
import * as GQL from "src/core/generated-graphql";
import { makeIDQuery } from "./idQuery";

function schema() {
  const dir = resolve(process.cwd(), "../../graphql/schema");
  const files = [
    join(dir, "schema.graphql"),
    ...readdirSync(join(dir, "types")).map((f) => join(dir, "types", f)),
  ];
  return buildSchema(files.map((f) => readFileSync(f, "utf8")).join("\n"), {
    assumeValid: true,
  });
}

const lists = {
  audios: [GQL.FindAudiosDocument, "id"],
  galleries: [GQL.FindGalleriesDocument, "id"],
  groups: [GQL.FindGroupsDocument, "id name"],
  images: [GQL.FindImagesDocument, "id"],
  performers: [GQL.FindPerformersDocument, "id name"],
  scenes: [GQL.FindScenesDocument, "id"],
  scene_markers: [GQL.FindSceneMarkersDocument, "id"],
  stories: [GQL.FindStoriesDocument, "id"],
  studios: [GQL.FindStudiosDocument, "id name"],
  tags: [GQL.FindTagsForListDocument, "id name"],
} as const;

it("only asks for ids and names, and is valid for all ten lists", () => {
  const s = schema();
  for (const [name, [document, fields]] of Object.entries(lists)) {
    const query = makeIDQuery(document);
    const text = print(query).replace(/\s+/g, " ");
    expect(text, name).toContain(`{ ${name} { ${fields} } }`);
    expect(text, name).not.toContain("fragment");
    expect(validate(s, parse(print(query))), name).toEqual([]);
  }
});
