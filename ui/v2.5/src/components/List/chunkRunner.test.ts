import { ApolloError } from "@apollo/client";
import { GraphQLError } from "graphql";
import { describe, expect, it, vi } from "vitest";
import { notFound, runInChunks } from "./chunkRunner";

const ids = (n: number) => Array.from({ length: n }, (_, i) => String(i + 1));

// what the server answers when it refuses a request
const refused = (message: string) =>
  new ApolloError({ graphQLErrors: [new GraphQLError(message)] });

/** A server that refuses every request with one of these ids in it. */
function server(errors: Record<string, string> = {}) {
  return vi.fn(async (part: string[]) => {
    const bad = part.find((id) => id in errors);
    if (bad) throw refused(errors[bad]);
  });
}

describe("applying in parts", () => {
  it("sends the ids a part at a time and tells the progress", async () => {
    const apply = server();
    const onProgress = vi.fn();
    const result = await runInChunks(ids(1201), apply, {
      chunkSize: 500,
      onProgress,
    });
    expect(apply.mock.calls.map(([part]) => part.length)).toEqual([
      500, 500, 201,
    ]);
    expect(apply.mock.calls.flatMap(([part]) => part)).toEqual(ids(1201));
    expect(onProgress.mock.calls.map(([done]) => done)).toEqual([
      500, 1000, 1201,
    ]);
    expect(result).toEqual({
      total: 1201,
      applied: 1201,
      missing: [],
      failed: [],
      stopped: false,
    });
  });

  it("stops between parts, and keeps what was applied", async () => {
    const apply = server();
    let stopped = false;
    const result = await runInChunks(ids(1500), apply, {
      chunkSize: 500,
      onProgress: () => {
        stopped = true;
      },
      isStopped: () => stopped,
    });
    expect(apply).toHaveBeenCalledOnce();
    expect(result.applied).toBe(500);
    expect(result.stopped).toBe(true);
    expect(result.error).toBeUndefined();
  });

  it("finds an item that no longer exists by halving, and skips it", async () => {
    const apply = server({ "300": "scene with id 300 not found" });
    const result = await runInChunks(ids(1000), apply, {
      chunkSize: 500,
      isMissing: notFound("scene"),
    });
    expect(result.applied).toBe(999);
    expect(result.missing).toEqual(["300"]);
    expect(result.failed).toEqual([]);
    expect(result.stopped).toBe(false);
    // every other item was applied once
    const applied = apply.mock.calls
      .map(([part]) => part)
      .filter((part) => !part.includes("300"))
      .flat();
    expect(applied.sort()).toEqual(
      ids(1000)
        .filter((id) => id !== "300")
        .sort()
    );
    // halving 500 takes a few requests, not one per item
    expect(apply.mock.calls.length).toBeLessThan(25);
  });

  it("lists an item the server refuses, and goes on with the rest", async () => {
    const apply = server({ "7": "locked", "900": "locked too" });
    const result = await runInChunks(ids(1000), apply, {
      chunkSize: 500,
      isMissing: notFound("scene"),
    });
    expect(result.applied).toBe(998);
    expect(result.missing).toEqual([]);
    expect(result.failed).toEqual([
      { id: "7", error: "locked" },
      { id: "900", error: "locked too" },
    ]);
    expect(result.stopped).toBe(false);
  });

  it("doesn't take another item's id for a missing one", async () => {
    const apply = server({ "5": "studio with id 5 not found" });
    const result = await runInChunks(ids(10), apply, {
      chunkSize: 500,
      isMissing: notFound("scene"),
    });
    expect(result.missing).toEqual([]);
    expect(result.failed).toEqual([
      { id: "5", error: "studio with id 5 not found" },
    ]);
  });

  it("stops when the server can't be reached, without halving", async () => {
    const apply = vi.fn(async () => {
      throw new ApolloError({ networkError: new Error("Failed to fetch") });
    });
    const result = await runInChunks(ids(1000), apply, { chunkSize: 500 });
    expect(apply).toHaveBeenCalledOnce();
    expect(result.applied).toBe(0);
    expect(result.stopped).toBe(true);
    expect(result.error).toBe("Failed to fetch");
    // the part sent may have been saved or not
    expect(result.unanswered).toBe(500);
  });

  it("stops when every item fails, as the error isn't about them", async () => {
    const apply = vi.fn(async () => {
      throw refused("Not authorized");
    });
    const result = await runInChunks(ids(12345), apply, { chunkSize: 500 });
    expect(result.applied).toBe(0);
    expect(result.failed).toHaveLength(5);
    expect(result.stopped).toBe(true);
    expect(result.error).toBe("Not authorized");
    expect(apply.mock.calls.length).toBeLessThan(25);
  });
});
