import { QueryResult } from "@apollo/client";
import Mousetrap from "mousetrap";
import React, {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Button } from "react-bootstrap";
import { FormattedMessage, IntlShape, useIntl } from "react-intl";
import { useToast } from "src/hooks/Toast";
import { IHasID } from "src/utils/data";
import { makeIDQuery } from "./idQuery";

/**
 * Up to this many, the items are loaded, so that every action has them. With
 * more, only their ids are.
 */
export const MAX_LOADED_RESULTS = 1000;
const REQUEST_SIZE = 250;

// actions take a while from here on
const MANY_RESULTS = 100000;

type Variables = Record<string, unknown> & {
  filter?: Record<string, unknown>;
};

/**
 * Identifies what a list finds, whatever its order and page are. A selection of
 * all results is only valid for this.
 */
export function resultsKey(variables: Variables | undefined) {
  const { filter, ...others } = variables ?? {};
  return JSON.stringify([filter?.q ?? "", others]);
}

/** The list found other items while they were loaded. */
export class ResultsChangedError extends Error {}

/**
 * Loads every item with the query of the list, a part at a time. They must be
 * as many as the list showed: if one is added or removed in the meantime,
 * another one can move to the next or the last part, and be there twice or
 * missing.
 */
export async function loadAllResults<E extends IHasID>(
  loadPage: (page: number, perPage: number) => Promise<E[]>,
  expected: number,
  max = MAX_LOADED_RESULTS
) {
  const items = new Map<string, E>();
  // one more than the limit, to know that there are more
  for (let page = 1; (page - 1) * REQUEST_SIZE <= max; page++) {
    const loaded = await loadPage(page, REQUEST_SIZE);
    for (const item of loaded) items.set(item.id, item);
    if (loaded.length < REQUEST_SIZE) break;
  }
  if (items.size !== expected || items.size > max) {
    throw new ResultsChangedError();
  }
  return Array.from(items.values());
}

/**
 * Loads the ids of all results at once, and only if none was added or removed
 * meanwhile.
 */
export async function loadIDsOnly<E extends IHasID>(
  loadPage: (page: number, perPage: number) => Promise<E[]>,
  expected: number
) {
  const items = new Map<string, E>();
  for (const item of await loadPage(1, -1)) items.set(item.id, item);
  if (items.size !== expected) throw new ResultsChangedError();
  return Array.from(items.values());
}

export interface ISelectAllResults {
  /** how many items the list finds */
  total: number;
  /** whether there are more than on this page */
  canSelect: boolean;
  loading: boolean;
  isPageSelected: boolean;
  /** whether all results were selected, and none of them was unticked */
  isAllSelected: boolean;
  /** whether the list finds a different number of items since then */
  hasChanged: boolean;
  select: () => void;
  /** whether the selected items only have an id, and some of them a name */
  idsOnly: boolean;
  /** why an action that needs loaded items can't be used, if it can't */
  blockedReason?: string;
  /** whether such an action can't be used. Also tells the user. */
  blocks: () => boolean;
}

export function useSelectAllResults<T extends QueryResult, E extends IHasID>({
  result,
  getItems,
  items,
  totalCount,
  selectedIds,
  selectItems,
  selectNone,
}: {
  result: T;
  getItems: (data: T) => E[];
  items: E[];
  totalCount: number;
  selectedIds: Set<string>;
  selectItems: (items: E[]) => void;
  selectNone: () => void;
}) {
  const Toast = useToast();
  const intl = useIntl();
  const [loading, setLoading] = useState(false);
  // set while all results are selected
  const [selected, setSelected] = useState<{
    key: string;
    total: number;
    count: number;
    idsOnly: boolean;
  }>();

  const key = resultsKey(result.variables);
  const currentKey = useRef(key);
  currentKey.current = key;
  // A selection that's changed while the results load is kept. Each change
  // makes a new set.
  const currentSelection = useRef(selectedIds);
  currentSelection.current = selectedIds;
  const generation = useRef(0);

  const canSelect = totalCount > items.length;

  const select = useCallback(async () => {
    if (loading) return;
    const { client, observable, variables } = result;

    const started = { selection: selectedIds, generation: generation.current };
    setLoading(true);
    try {
      const idsOnly = totalCount > MAX_LOADED_RESULTS;
      const query = idsOnly ? makeIDQuery(observable.query) : observable.query;
      const loadPage = async (page: number, perPage: number) => {
        const { data } = await client.query({
          query,
          variables: {
            ...variables,
            filter: { ...variables?.filter, page, per_page: perPage },
          },
          // what the list finds now, without filling the cache
          fetchPolicy: "no-cache",
        });
        return getItems({ data } as T);
      };
      let loaded: E[];
      if (idsOnly) {
        // all at once, and also only if none was added or removed meanwhile
        loaded = await loadIDsOnly(loadPage, totalCount);
      } else {
        loaded = await loadAllResults(loadPage, totalCount);
      }

      // not if the filter or the selection was changed in the meantime
      if (
        currentKey.current !== resultsKey(variables) ||
        currentSelection.current !== started.selection ||
        generation.current !== started.generation
      ) {
        return;
      }

      selectItems(loaded);
      setSelected({
        key: currentKey.current,
        total: totalCount,
        count: loaded.length,
        idsOnly,
      });
    } catch (e) {
      if (e instanceof ResultsChangedError) {
        // the count of the list can be from the cache, so that a second try
        // would fail the same way
        result.refetch().catch(() => {});
        Toast.error(intl.formatMessage({ id: "list.results_changed_loading" }));
      } else {
        Toast.error(e);
      }
    } finally {
      setLoading(false);
    }
  }, [
    loading,
    result,
    getItems,
    selectItems,
    totalCount,
    selectedIds,
    Toast,
    intl,
  ]);

  // Another filter finds other items, and the selected ones would be out of
  // sight. Sorting and paging keep the selection.
  useEffect(() => {
    if (selected && selected.key !== key) {
      setSelected(undefined);
      selectNone();
    }
  }, [selected, key, selectNone]);

  useEffect(() => {
    if (!canSelect) return;
    Mousetrap.bind("s r", () => {
      select();
    });
    return () => {
      Mousetrap.unbind("s r");
    };
  }, [canSelect, select]);

  // all of them unticked by hand
  useEffect(() => {
    if (selected && selectedIds.size === 0) setSelected(undefined);
  }, [selected, selectedIds]);

  const forget = useCallback(() => {
    generation.current++;
    setSelected(undefined);
  }, []);

  const allResults: ISelectAllResults = useMemo(() => {
    const isAllSelected = !!selected && selectedIds.size === selected.count;
    const idsOnly = !!selected?.idsOnly && selectedIds.size > 0;
    const blockedReason = idsOnly
      ? intl.formatMessage(
          { id: "list.needs_fewer_items" },
          { max: MAX_LOADED_RESULTS }
        )
      : undefined;
    return {
      total: totalCount,
      canSelect,
      loading,
      isPageSelected:
        items.length > 0 && items.every((i) => selectedIds.has(i.id)),
      isAllSelected,
      // also if some were unticked since
      hasChanged:
        !!selected && selectedIds.size > 0 && selected.total !== totalCount,
      select,
      idsOnly,
      blockedReason,
      blocks: () => {
        if (blockedReason) {
          Toast.toast({ content: blockedReason, variant: "warning" });
        }
        return idsOnly;
      },
    };
  }, [
    selected,
    selectedIds,
    totalCount,
    canSelect,
    loading,
    items,
    select,
    intl,
    Toast,
  ]);

  return { allResults, forget };
}

/** The entry for the menu of a list. */
export function selectAllResultsOperation(
  intl: IntlShape,
  allResults: ISelectAllResults | undefined
) {
  return {
    text: intl.formatMessage(
      { id: "actions.select_all_results" },
      { count: allResults?.total ?? 0 }
    ),
    onClick: () => allResults?.select(),
    isDisplayed: () => !!allResults?.canSelect,
  };
}

/** Offers to select all results, once all items of the page are selected. */
export const SelectAllResultsBanner: React.FC<{
  allResults: ISelectAllResults;
  onSelectNone: () => void;
}> = ({ allResults, onSelectNone }) => {
  const { total, canSelect, loading, isPageSelected } = allResults;
  const { isAllSelected, hasChanged, select } = allResults;

  function link(id: string, onClick: () => void) {
    return (
      <Button
        variant="link"
        className="p-0 align-baseline"
        onClick={onClick}
        disabled={loading}
      >
        <FormattedMessage id={id} values={{ count: total }} />
      </Button>
    );
  }

  if (hasChanged || isAllSelected) {
    return (
      <div className="select-all-results">
        <FormattedMessage
          id={hasChanged ? "list.results_changed" : "list.all_results_selected"}
          values={{ count: total }}
        />{" "}
        {hasChanged && canSelect && <>{link("list.select_again", select)} </>}
        {link("actions.select_none", onSelectNone)}
        {total > MANY_RESULTS && (
          <>
            {" "}
            <FormattedMessage id="list.many_results" />
          </>
        )}
      </div>
    );
  }

  if (!isPageSelected || !canSelect) return null;

  return (
    <div className="select-all-results">
      <FormattedMessage id="list.page_selected" />{" "}
      {link("actions.select_all_results", select)}
    </div>
  );
};
