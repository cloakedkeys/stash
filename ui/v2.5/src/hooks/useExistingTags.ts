import { useEffect, useState } from "react";
import { ApolloError } from "@apollo/client";
import type { Tag } from "src/components/Tags/TagSelect";
import { queryFindTagsByIDForSelect } from "src/core/StashService";

// Asking for all at once fails if one of them was deleted or merged.
export async function findExistingTags(ids: string[]): Promise<Tag[]> {
  const tags = await Promise.all(
    ids.map(async (id) => {
      try {
        return (await queryFindTagsByIDForSelect([id])).data.findTags.tags;
      } catch (e) {
        // without an answer, it isn't known if it exists
        if (e instanceof ApolloError && e.graphQLErrors.length) return [];
        throw e;
      }
    })
  );
  return tags.flat();
}

/** The tags of the IDs that still exist, or undefined until they're loaded. */
export function useExistingTags(ids: string[]) {
  const [tags, setTags] = useState<Tag[]>();
  const key = ids.join();

  useEffect(() => {
    let isCurrent = true;
    findExistingTags(key ? key.split(",") : []).then(
      (found) => isCurrent && setTags(found),
      () => isCurrent && setTags(undefined)
    );
    return () => {
      isCurrent = false;
    };
  }, [key]);

  return tags;
}
