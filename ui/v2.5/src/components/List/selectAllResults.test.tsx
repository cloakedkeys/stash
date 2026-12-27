import { renderToStaticMarkup } from "react-dom/server";
import { IntlProvider } from "react-intl";
import { describe, expect, it, vi } from "vitest";
import messages from "src/locales/en-GB.json";
import flattenMessages from "src/utils/flattenMessages";
import {
  ISelectAllResults,
  loadAllResults,
  loadIDsOnly,
  ResultsChangedError,
  resultsKey,
  SelectAllResultsBanner,
} from "./selectAllResults";

const library = (n: number) =>
  Array.from({ length: n }, (_, i) => ({ id: String(i) }));

describe("loading all results", () => {
  const load = (items: { id: string }[]) =>
    vi.fn(async (page: number, perPage: number) =>
      items.slice((page - 1) * perPage, page * perPage)
    );

  it.each([
    [0, 1],
    [30, 1],
    [250, 2],
    [600, 3],
    [1000, 5],
  ])("loads %i items in %i requests", async (count, requests) => {
    const loadPage = load(library(count));
    expect(await loadAllResults(loadPage, count)).toHaveLength(count);
    expect(loadPage).toHaveBeenCalledTimes(requests);
  });

  it("has each item once", async () => {
    const twice = [...library(250), { id: "249" }, { id: "250" }];
    expect(await loadAllResults(load(twice), 251)).toHaveLength(251);
  });

  it.each([
    [
      "one was added, and one is there twice",
      [...library(250), { id: "249" }, { id: "250" }],
      250,
    ],
    ["one was removed, and one was skipped", library(299), 300],
    ["there are more than the limit now", library(1001), 1000],
  ])("refuses the items if %s", async (_, items, expected) => {
    await expect(loadAllResults(load(items), expected)).rejects.toThrow(
      ResultsChangedError
    );
  });
});

describe("loading only the ids of more", () => {
  it("asks for all in one request", async () => {
    const loadPage = vi.fn(async () => library(5000));
    expect(await loadIDsOnly(loadPage, 5000)).toHaveLength(5000);
    expect(loadPage).toHaveBeenCalledExactlyOnceWith(1, -1);
  });

  it("has each item once", async () => {
    const loaded = await loadIDsOnly(
      async () => [...library(1500), { id: "7" }],
      1500
    );
    expect(loaded).toHaveLength(1500);
  });

  it.each([
    ["one was added", library(1501), 1500],
    ["one was removed", library(1499), 1500],
  ])("refuses the items if %s", async (_, items, expected) => {
    await expect(loadIDsOnly(async () => items, expected)).rejects.toThrow(
      ResultsChangedError
    );
  });
});

it("tells apart what a list finds, but not its order and page", () => {
  const base = { filter: { q: "a", page: 1, sort: "title" }, scene_filter: {} };
  const key = resultsKey(base);
  expect(
    resultsKey({
      ...base,
      filter: { q: "a", page: 5, per_page: 9, sort: "date", direction: "DESC" },
    })
  ).toBe(key);
  expect(resultsKey({ ...base, filter: { q: "b" } })).not.toBe(key);
  expect(resultsKey({ ...base, scene_filter: { organized: true } })).not.toBe(
    key
  );
  expect(resultsKey({ filter: {} })).toBe(resultsKey({ filter: { q: "" } }));
});

describe("the line under the toolbar", () => {
  const show = (state: Partial<ISelectAllResults>) =>
    renderToStaticMarkup(
      <IntlProvider locale="en-GB" messages={flattenMessages(messages)}>
        <SelectAllResultsBanner
          onSelectNone={() => {}}
          allResults={{
            total: 300,
            canSelect: true,
            idsOnly: false,
            blocks: () => false,
            loading: false,
            isPageSelected: false,
            isAllSelected: false,
            hasChanged: false,
            select: () => {},
            ...state,
          }}
        />
      </IntlProvider>
    ).replace(/<[^>]+>/g, "");

  it("is only there once the page is selected and there are more", () => {
    expect(show({})).toBe("");
    expect(show({ isPageSelected: true, canSelect: false })).toBe("");
    expect(show({ isPageSelected: true })).toBe(
      "All items on this page are selected. Select all 300 results"
    );
  });

  it("says that actions on very many take a while", () => {
    expect(show({ isAllSelected: true, total: 100000 })).not.toContain("while");
    expect(show({ isAllSelected: true, total: 100001 })).toContain("a while");
  });

  it("shows that all are selected, or that the results changed", () => {
    expect(show({ isAllSelected: true })).toBe(
      "All 300 results are selected. Select None"
    );
    expect(show({ isAllSelected: true, hasChanged: true })).toContain(
      "Select again"
    );
  });

  it("still says that the results changed after one is unticked", () => {
    expect(show({ hasChanged: true, isPageSelected: false })).toBe(
      "The results have changed since you selected them. Select again Select None"
    );
  });
});
