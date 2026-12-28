interface IGroupableTag {
  id: string;
  parents?: { id: string; name: string; sort_name?: string | null }[];
}

export interface ITagGroup<T> {
  /** undefined for the tags without a parent */
  parent?: { id: string; name: string };
  tags: T[];
}

/**
 * Groups tags by their parents. A tag with several parents is in each of their
 * groups. The tags without a parent come first, then the groups by the sort
 * name of the parent, so the user can choose their order.
 *
 * While searching, the tags are sorted by how well they match. Then the group
 * with the best match comes first, so that Enter still chooses it.
 */
export function groupByParent<T extends IGroupableTag>(
  tags: T[],
  searching: boolean
): ITagGroup<T>[] {
  const top: ITagGroup<T> = { tags: [] };
  const groups = new Map<string, ITagGroup<T> & { sortName: string }>();
  const order: ITagGroup<T>[] = [];

  for (const tag of tags) {
    if (!tag.parents?.length) {
      if (!top.tags.length) order.push(top);
      top.tags.push(tag);
      continue;
    }

    for (const parent of tag.parents) {
      let group = groups.get(parent.id);
      if (!group) {
        const sortName = parent.sort_name || parent.name;
        group = { parent, sortName, tags: [] };
        groups.set(parent.id, group);
        order.push(group);
      }
      group.tags.push(tag);
    }
  }

  if (searching) return order;

  return [
    ...(top.tags.length ? [top] : []),
    ...[...groups.values()].sort((a, b) =>
      a.sortName.localeCompare(b.sortName, undefined, { numeric: true })
    ),
  ];
}
