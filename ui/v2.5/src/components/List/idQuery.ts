import {
  DocumentNode,
  FieldNode,
  FragmentDefinitionNode,
  Kind,
  OperationDefinitionNode,
  SelectionSetNode,
  visit,
} from "graphql";

// what the delete dialogs show of an item
const KEPT = ["id", "name"];

function findFields(
  set: SelectionSetNode,
  fragments: Map<string, FragmentDefinitionNode>
): FieldNode[] {
  return set.selections.flatMap((s) => {
    if (s.kind === Kind.FIELD) return [s];
    const inner =
      s.kind === Kind.INLINE_FRAGMENT ? s : fragments.get(s.name.value);
    return inner ? findFields(inner.selectionSet, fragments) : [];
  });
}

/**
 * Makes a query from the one of a list that finds the same items, but only asks
 * for their ids, and names if they have one: findTags { tags { id name } }.
 */
export function makeIDQuery(query: DocumentNode): DocumentNode {
  const operation = query.definitions.find(
    (d): d is OperationDefinitionNode => d.kind === Kind.OPERATION_DEFINITION
  )!;
  const fragments = new Map(
    query.definitions
      .filter((d) => d.kind === Kind.FRAGMENT_DEFINITION)
      .map((d) => [d.name.value, d])
  );

  const find = operation.selectionSet.selections[0] as FieldNode;
  const list = findFields(find.selectionSet!, fragments).find((f) =>
    findFields(
      f.selectionSet ?? { kind: Kind.SELECTION_SET, selections: [] },
      fragments
    ).some((c) => c.name.value === "id")
  )!;
  const names = findFields(list.selectionSet!, fragments).map(
    (f) => f.name.value
  );
  const kept = KEPT.filter((name) => names.includes(name));

  const field = (node: FieldNode, selections: FieldNode[]): FieldNode => ({
    ...node,
    selectionSet: { kind: Kind.SELECTION_SET, selections },
  });
  const ids = field(
    list,
    kept.map((value) => ({
      kind: Kind.FIELD,
      name: { kind: Kind.NAME, value },
    }))
  );

  // a query must use all of its variables
  const used = new Set<string>();
  visit(
    { ...find, selectionSet: undefined },
    {
      Variable: (v) => {
        used.add(v.name.value);
      },
    }
  );

  return {
    kind: Kind.DOCUMENT,
    definitions: [
      {
        ...operation,
        variableDefinitions: operation.variableDefinitions?.filter((v) =>
          used.has(v.variable.name.value)
        ),
        name: {
          kind: Kind.NAME,
          value: `${operation.name?.value ?? "Find"}IDs`,
        },
        selectionSet: {
          kind: Kind.SELECTION_SET,
          selections: [field(find, [ids])],
        },
      },
    ],
  };
}
