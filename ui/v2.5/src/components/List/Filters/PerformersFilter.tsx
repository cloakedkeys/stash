import React, { ReactNode, useMemo } from "react";
import {
  PerformersCriterion,
  PerformersCriterionOption,
} from "src/models/list-filter/criteria/performers";
import {
  CriterionModifier,
  FindPerformersForSelectQueryVariables,
  PerformerDataFragment,
  PerformerFilterType,
  useFindPerformersForSelectQuery,
} from "src/core/generated-graphql";
import { ObjectsFilter } from "./SelectableFilter";
import { sortByRelevance } from "src/utils/query";
import { ListFilterModel } from "src/models/list-filter/filter";
import { CriterionOption } from "src/models/list-filter/criteria/criterion";
import {
  IUseQueryHookProps,
  makeQueryVariables,
  setObjectFilter,
  useLabeledIdFilterState,
} from "./LabeledIdFilter";
import { SidebarListFilter } from "./SidebarListFilter";
import { FormattedMessage } from "react-intl";

interface IPerformersFilter {
  criterion: PerformersCriterion;
  setCriterion: (c: PerformersCriterion) => void;
}

interface IHasModifier {
  modifier: CriterionModifier;
}

export function queryVariables(
  query: string,
  f?: ListFilterModel,
  optionType?: string
): FindPerformersForSelectQueryVariables {
  const performerFilter: PerformerFilterType = {};

  // PerformerFilterType.marker_count and markers_filter match performers on the
  // marker's scene (performers_scenes), whereas a marker's own performers need
  // not be in its scene (DF-5 rule 2).
  if (f && optionType !== "marker_performers") {
    const filterOutput = f.makeFilter();

    // if performer modifier is includes, take it out of the filter
    if (
      (filterOutput.performers as IHasModifier)?.modifier ===
      CriterionModifier.Includes
    ) {
      delete filterOutput.performers;

      // TODO - look for same in AND?
    }

    setObjectFilter(performerFilter, f.mode, filterOutput);
  }

  return makeQueryVariables(query, { performer_filter: performerFilter });
}

function sortResults(
  query: string,
  performers?: Pick<PerformerDataFragment, "name" | "alias_list" | "id">[]
) {
  return sortByRelevance(
    query,
    performers ?? [],
    (p) => p.name,
    (p) => p.alias_list
  ).map((p) => {
    return {
      id: p.id,
      label: p.name,
    };
  });
}

function usePerformerQueryFilter(props: IUseQueryHookProps) {
  const { q: query, filter: f, skip, filterHook } = props;
  const appliedFilter = filterHook && f ? filterHook(f.clone()) : f;

  const { data, loading } = useFindPerformersForSelectQuery({
    variables: queryVariables(query, appliedFilter),
    skip,
  });

  const results = useMemo(
    () => sortResults(query, data?.findPerformers.performers),
    [data, query]
  );

  return { results, loading };
}

function useMarkerPerformerQueryFilter(props: IUseQueryHookProps) {
  const { q: query, filter: f, skip, filterHook } = props;
  const appliedFilter = filterHook && f ? filterHook(f.clone()) : f;

  const { data, loading } = useFindPerformersForSelectQuery({
    variables: queryVariables(query, appliedFilter, "marker_performers"),
    skip,
  });

  const results = useMemo(
    () => sortResults(query, data?.findPerformers.performers),
    [data, query]
  );

  return { results, loading };
}

function usePerformerQuery(query: string, skip?: boolean) {
  return usePerformerQueryFilter({ q: query, skip: !!skip });
}

const PerformersFilter: React.FC<IPerformersFilter> = ({
  criterion,
  setCriterion,
}) => {
  // "only" isn't offered where the filter refuses it, as in the groups
  // list (#2235)
  const canIncludeOnly = criterion
    .modifierCriterionOption()
    .modifierOptions.includes(CriterionModifier.Equals);

  return (
    <ObjectsFilter
      criterion={criterion}
      setCriterion={setCriterion}
      useResults={usePerformerQuery}
      canIncludeOnly={canIncludeOnly}
    />
  );
};

export const SidebarPerformersFilter: React.FC<{
  title?: ReactNode;
  option?: CriterionOption;
  filter: ListFilterModel;
  setFilter: (f: ListFilterModel) => void;
  filterHook?: (f: ListFilterModel) => ListFilterModel;
  sectionID?: string;
}> = ({
  title = <FormattedMessage id="performers" />,
  option = PerformersCriterionOption,
  filter,
  setFilter,
  filterHook,
  sectionID = "performers",
}) => {
  const state = useLabeledIdFilterState({
    filter,
    setFilter,
    filterHook,
    option,
    useQuery:
      option.type === "marker_performers"
        ? useMarkerPerformerQueryFilter
        : usePerformerQueryFilter,
  });

  return (
    <SidebarListFilter
      {...state}
      data-type={option.type}
      title={title}
      sectionID={sectionID}
    />
  );
};

export default PerformersFilter;
