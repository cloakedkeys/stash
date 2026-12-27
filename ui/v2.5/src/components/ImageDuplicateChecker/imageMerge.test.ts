import { expect, it } from "vitest";
import {
  DuplicateImage,
  mergedValues,
  mergeIntoBest,
  pickKept,
  tickedImages,
} from "./imageMerge";

const image = (
  id: string,
  file: { side?: number; size?: number; time?: string; path?: string } = {},
  details: object = {}
) =>
  ({
    id,
    visual_files: [
      {
        width: file.side ?? 10,
        height: file.side ?? 10,
        size: file.size ?? 1,
        mod_time: file.time ?? "2020-01-01T00:00:00Z",
        path: file.path ?? `/${id}.jpg`,
      },
    ],
    tags: [],
    performers: [],
    urls: [],
    ...details,
  }) as unknown as DuplicateImage;

it("keeps the largest resolution, then the largest file, then the first path", () => {
  const small = image("small", { side: 10, size: 900 });
  const large = image("large", { side: 20, size: 5 });
  const larger = image("larger", { side: 20, size: 7 });
  expect(pickKept.resolution([small, large, larger])).toBe(larger);
  expect(pickKept.file([small, large, larger])).toBe(small);

  const b = image("1", { path: "/b.jpg" });
  const a = image("2", { path: "/a.jpg" });
  expect(pickKept.resolution([b, a])).toBe(a);
  expect(
    mergeIntoBest([
      [b, a],
      [small, large],
    ])
  ).toEqual([
    { keep: a, others: [b] },
    { keep: large, others: [small] },
  ]);
});

it("joins groups that share an image, so it's not kept and merged away", () => {
  // A has files of two phashes: one like B's, one like C's
  const b = image("B", { side: 30 });
  const a = image("A", { side: 20 });
  const c = image("C", { side: 10 });
  const d = image("D");
  const e = image("E");
  // the server's objects for the same image can be different ones
  const merges = mergeIntoBest([
    [a, b],
    [{ ...c }, { ...a }],
    [d, e],
  ]);
  expect(
    merges.map((m) => [m.keep.id, m.others.map((i) => i.id).sort()])
  ).toEqual([
    ["B", ["A", "C"]],
    ["D", ["E"]],
  ]);
});

it("counts an image in two groups once, so that it's deleted once", () => {
  const [a, b, c] = ["A", "B", "C"].map((id) => image(id));
  const ticked = tickedImages(
    [
      [a, b],
      [{ ...a }, c],
    ],
    new Set(["A", "C"])
  );
  expect(ticked.map((i) => i.id)).toEqual(["A", "C"]);
});

it("keeps the oldest or the youngest", () => {
  const old = image("old", { time: "2019-01-01T00:00:00Z" });
  const young = image("young", { time: "2021-01-01T00:00:00Z" });
  expect(pickKept.oldest([young, old])).toBe(old);
  expect(pickKept.youngest([old, young])).toBe(young);
});

it("copes with an image without a file", () => {
  const none = { ...image("none"), visual_files: [] } as DuplicateImage;
  const some = image("some");
  expect(pickKept.resolution([none, some])).toBe(some);
});

it("joins lists, and only fills in what is missing", () => {
  const keep = image(
    "1",
    {},
    { title: "Kept", tags: [{ id: "t1" }], urls: ["u1"], details: "" }
  );
  const others = [
    image(
      "2",
      {},
      { title: "Two", tags: [{ id: "t1" }, { id: "t2" }], urls: ["u1"] }
    ),
    image(
      "3",
      {},
      { details: "Three", performers: [{ id: "p" }], studio: { id: "s" } }
    ),
  ];
  expect(mergedValues({ keep, others })).toEqual({
    id: "1",
    tag_ids: ["t1", "t2"],
    performer_ids: ["p"],
    details: "Three",
    studio_id: "s",
  });
  expect(mergedValues({ keep, others: [image("4")] })).toEqual({ id: "1" });
});
