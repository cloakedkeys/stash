import { ApolloError } from "@apollo/client";
import { GraphQLError } from "graphql";
import { expect, it, vi } from "vitest";
import { findExistingTags } from "./useExistingTags";

const find = vi.hoisted(() => vi.fn());
vi.mock("src/core/StashService", () => ({ queryFindTagsByIDForSelect: find }));

const answer = (id: string) => ({ data: { findTags: { tags: [{ id }] } } });

it("leaves out a tag that was deleted", async () => {
  find.mockImplementation(async ([id]: string[]) => {
    if (id === "2") {
      throw new ApolloError({ graphQLErrors: [new GraphQLError("not found")] });
    }
    return answer(id);
  });
  expect(await findExistingTags(["1", "2", "3"])).toEqual([
    { id: "1" },
    { id: "3" },
  ]);
});

it("doesn't take a missing answer for a deleted tag", async () => {
  find.mockRejectedValue(new ApolloError({ networkError: new Error("off") }));
  await expect(findExistingTags(["1"])).rejects.toThrow();
});
