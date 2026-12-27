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
import { FormattedMessage, IntlShape } from "react-intl";
import { useToast } from "src/hooks/Toast";
import { IHasID } from "src/utils/data";

/** The items are loaded, so that every action has them. */
export const MAX_LOADED_RESULTS = 1000;
const REQUEST_SIZE = 250;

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

/** Loads every item with the query of the list, a part at a time. */
export async function loadAllResults<E extends IHasID>(
  loadPage: (page: number, perPage: number) => Promise<E[]>,
  max = MAX_LOADED_RESULTS
) {
  const items = new Map<string, E>();
  for (let page = 1; (page - 1) * REQUEST_SIZE < max; page++) {
    const loaded = await loadPage(page, REQUEST_SIZE);
    // an item can move to the next page if one is added in the meantime
    for (const item of loaded) items.set(item.id, item);
    if (loaded.length < REQUEST_SIZE) break;
  }
  return Array.from(items.values());
}

export interface ISelectAllResults {
  /** how many items the list finds */
  total: number;
  /** whether there are more than on this page, but not too many */
  canSelect: boolean;
  tooMany: boolean;
  loading: boolean;
  isPageSelected: boolean;
  /** whether all results were selected, and none of them was unticked */
  isAllSelected: boolean;
  /** whether the list finds a different number of items since then */
  hasChanged: boolean;
  select: () => void;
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
  const [loading, setLoading] = useState(false);
  // set while all results are selected
  const [selected, setSelected] = useState<{
    key: string;
    total: number;
    count: number;
  }>();

  const key = resultsKey(result.variables);
  const currentKey = useRef(key);
  currentKey.current = key;

  const canSelect =
    totalCount > items.length && totalCount <= MAX_LOADED_RESULTS;

  const select = useCallback(async () => {
    if (loading) return;
    const { client, observable, variables } = result;

    setLoading(true);
    try {
      const loaded = await loadAllResults(async (page, perPage) => {
        const { data } = await client.query({
          query: observable.query,
          variables: {
            ...variables,
            filter: { ...variables?.filter, page, per_page: perPage },
          },
          // what the list finds now, without filling the cache
          fetchPolicy: "no-cache",
        });
        return getItems({ data } as T);
      });

      // not if the filter was changed in the meantime
      if (currentKey.current !== resultsKey(variables)) return;

      selectItems(loaded);
      setSelected({
        key: currentKey.current,
        total: totalCount,
        count: loaded.length,
      });
    } catch (e) {
      Toast.error(e);
    } finally {
      setLoading(false);
    }
  }, [loading, result, getItems, selectItems, totalCount, Toast]);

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

  const forget = useCallback(() => setSelected(undefined), []);

  const allResults: ISelectAllResults = useMemo(() => {
    const isAllSelected = !!selected && selectedIds.size === selected.count;
    return {
      total: totalCount,
      canSelect,
      tooMany: totalCount > MAX_LOADED_RESULTS,
      loading,
      isPageSelected:
        items.length > 0 && items.every((i) => selectedIds.has(i.id)),
      isAllSelected,
      hasChanged: isAllSelected && selected.total !== totalCount,
      select,
    };
  }, [selected, selectedIds, totalCount, canSelect, loading, items, select]);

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
  const { total, canSelect, tooMany, loading, isPageSelected } = allResults;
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

  if (isAllSelected) {
    return (
      <div className="select-all-results">
        <FormattedMessage
          id={hasChanged ? "list.results_changed" : "list.all_results_selected"}
          values={{ count: total }}
        />{" "}
        {hasChanged && canSelect && <>{link("list.select_again", select)} </>}
        {link("actions.select_none", onSelectNone)}
      </div>
    );
  }

  if (!isPageSelected || !(canSelect || tooMany)) return null;

  return (
    <div className="select-all-results">
      <FormattedMessage id="list.page_selected" />{" "}
      {canSelect ? (
        link("actions.select_all_results", select)
      ) : (
        <FormattedMessage
          id="list.too_many_results"
          values={{ count: total, max: MAX_LOADED_RESULTS }}
        />
      )}
    </div>
  );
};
