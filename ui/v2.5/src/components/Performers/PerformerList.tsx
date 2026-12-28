import { Criterion } from "src/models/list-filter/criteria/criterion";
import {
  GroupPerformersCriterionOption,
  PerformersCriterion,
} from "src/models/list-filter/criteria/performers";
import { useListOperationShortcuts } from "../List/keyboardShortcuts";
import { useCanModify } from "src/hooks/CurrentUser";
import cloneDeep from "lodash-es/cloneDeep";
import React, { useCallback, useEffect } from "react";
import { FormattedMessage, useIntl } from "react-intl";
import { useHistory } from "react-router-dom";
import Mousetrap from "mousetrap";
import * as GQL from "src/core/generated-graphql";
import {
  IPerformerCountFilters,
  queryFindPerformers,
  useFindPerformers,
  usePerformersDestroy,
} from "src/core/StashService";
import { useFilteredItemList } from "../List/ItemList";
import { ListFilterModel } from "src/models/list-filter/filter";
import { DisplayMode } from "src/models/list-filter/types";
import { PerformerTagger } from "../Tagger/performers/PerformerTagger";
import { reverseMap, sortFieldToColumn } from "src/utils/data";
import { ExportDialog } from "../Shared/ExportDialog";
import { DeleteEntityDialog } from "../Shared/DeleteEntityDialog";
import { IPerformerCardExtraCriteria } from "./PerformerCard";
import { PerformerListTable } from "./PerformerListTable";
import { EditPerformersDialog } from "./EditPerformersDialog";
import { cmToImperial, cmToInches, kgToLbs } from "src/utils/units";
import TextUtils from "src/utils/text";
import { PerformerCardGrid } from "./PerformerCardGrid";
import { PerformerMergeModal } from "./PerformerMergeDialog";
import { View } from "../List/views";
import {
  FilteredListToolbar,
  IItemListOperation,
} from "../List/FilteredListToolbar";
import { PatchComponent, PatchContainerComponent } from "src/patch";
import useFocus from "src/utils/focus";
import {
  Sidebar,
  SidebarPane,
  SidebarPaneContent,
  SidebarStateContext,
  useSidebarState,
} from "../Shared/Sidebar";
import { useCloseEditDelete, useFilterOperations } from "../List/util";
import {
  FilteredSidebarHeader,
  useFilteredSidebarKeybinds,
} from "../List/Filters/FilterSidebar";
import {
  IListFilterOperation,
  ListOperations,
} from "../List/ListOperationButtons";
import { FilterTags } from "../List/FilterTags";
import { Pagination, PaginationIndex } from "../List/Pagination";
import { LoadedContent } from "../List/PagedList";
import { SidebarTagsFilter } from "../List/Filters/TagsFilter";
import { SidebarRatingFilter } from "../List/Filters/RatingFilter";
import { SidebarAgeFilter } from "../List/Filters/SidebarAgeFilter";
import { PerformerListFilterOptions } from "src/models/list-filter/performers";
import { Button } from "react-bootstrap";
import cx from "classnames";
import { FavoritePerformerCriterionOption } from "src/models/list-filter/criteria/favorite";
import { SidebarBooleanFilter } from "../List/Filters/BooleanFilter";
import { SidebarOptionFilter } from "../List/Filters/OptionFilter";
import { GenderCriterionOption } from "src/models/list-filter/criteria/gender";
import { selectAllResultsOperation } from "../List/selectAllResults";

export const FormatHeight = (height?: number | null) => {
  const intl = useIntl();
  if (!height) {
    return "";
  }

  const [feet, inches] = cmToImperial(height);

  return (
    <span className="performer-height">
      <span className="height-metric">
        {intl.formatNumber(height, {
          style: "unit",
          unit: "centimeter",
          unitDisplay: "short",
        })}
      </span>
      <span className="height-imperial">
        {intl.formatNumber(feet, {
          style: "unit",
          unit: "foot",
          unitDisplay: "narrow",
        })}
        {intl.formatNumber(inches, {
          style: "unit",
          unit: "inch",
          unitDisplay: "narrow",
        })}
      </span>
    </span>
  );
};

export const FormatAge = (
  birthdate?: string | null,
  deathdate?: string | null
) => {
  if (!birthdate) {
    return "";
  }
  const age = TextUtils.age(birthdate, deathdate);

  return (
    <span className="performer-age">
      <span className="age">{age}</span>
      <span className="birthdate"> ({birthdate})</span>
    </span>
  );
};

export const FormatWeight = (weight?: number | null) => {
  const intl = useIntl();
  if (!weight) {
    return "";
  }

  const lbs = kgToLbs(weight);

  return (
    <span className="performer-weight">
      <span className="weight-metric">
        {intl.formatNumber(weight, {
          style: "unit",
          unit: "kilogram",
          unitDisplay: "short",
        })}
      </span>
      <span className="weight-imperial">
        {intl.formatNumber(lbs, {
          style: "unit",
          unit: "pound",
          unitDisplay: "short",
        })}
      </span>
    </span>
  );
};

export function formatYearRange(
  start?: string | null,
  end?: string | null
): string | undefined {
  if (!start && !end) return undefined;

  return `${start ?? ""} - ${end ?? ""}`;
}

export const FormatCircumcised = (circumcised?: GQL.CircumcisedEnum | null) => {
  const intl = useIntl();
  if (!circumcised) {
    return "";
  }

  return (
    <span className="penis-circumcised">
      {intl.formatMessage({
        id: "circumcised_types." + circumcised,
      })}
    </span>
  );
};

export const FormatPenisLength = (penis_length?: number | null) => {
  const intl = useIntl();
  if (!penis_length) {
    return "";
  }

  const inches = cmToInches(penis_length);

  return (
    <span className="performer-penis-length">
      <span className="penis-length-metric">
        {intl.formatNumber(penis_length, {
          style: "unit",
          unit: "centimeter",
          unitDisplay: "short",
          maximumFractionDigits: 2,
        })}
      </span>
      <span className="penis-length-imperial">
        {intl.formatNumber(inches, {
          style: "unit",
          unit: "inch",
          unitDisplay: "narrow",
          maximumFractionDigits: 2,
        })}
      </span>
    </span>
  );
};

// list table columns whose sort field has a different name.
// The age column sorts by birthdate, so its direction is shown reversed.
const performerColumnSortMap: Record<string, string> = {
  height_cm: "height",
  weight_kg: "weight",
  penis_length_cm: "penis_length",
  scene_count: "scenes_count",
  gallery_count: "galleries_count",
  image_count: "images_count",
  age: "birthdate",
  favourite: "favorite",
};
const performerSortColumnMap = reverseMap(performerColumnSortMap);

function criteriaToFilter<T>(
  mode: GQL.FilterMode,
  criteria?: Criterion[],
  performer?: IPerformerCardExtraCriteria["performer"]
): T | undefined {
  if (!criteria?.length && !performer) return undefined;

  const filter = new ListFilterModel(mode, undefined);
  if (performer) {
    // The resolver already restricts the count to the performer on the card.
    // The Appears With panel also requires the performer whose page is open.
    const criterion = new PerformersCriterion(
      mode === GQL.FilterMode.Groups
        ? GroupPerformersCriterionOption
        : undefined
    );
    criterion.value.items = [performer];
    filter.criteria.push(criterion);
  }
  if (criteria) filter.criteria.push(...criteria);
  return filter.makeFilter() as T;
}

// converts the criteria the list is scoped by into filters for the performer
// count fields, so that the card counts match what the card links to
function makeCountFilters(
  extraCriteria?: IPerformerCardExtraCriteria
): IPerformerCountFilters | undefined {
  if (!extraCriteria) return undefined;

  const { scenes, images, galleries, groups, performer } = extraCriteria;
  const countFilters: IPerformerCountFilters = {
    scene_filter: criteriaToFilter(GQL.FilterMode.Scenes, scenes, performer),
    image_filter: criteriaToFilter(GQL.FilterMode.Images, images, performer),
    gallery_filter: criteriaToFilter(
      GQL.FilterMode.Galleries,
      galleries,
      performer
    ),
    group_filter: criteriaToFilter(GQL.FilterMode.Groups, groups, performer),
  };

  if (Object.values(countFilters).every((f) => f === undefined)) {
    return undefined;
  }

  return countFilters;
}

interface IPerformerList {
  studioScope?: GQL.StudioScopeInput;
  filterHook?: (filter: ListFilterModel) => ListFilterModel;
  view?: View;
  alterQuery?: boolean;
  extraCriteria?: IPerformerCardExtraCriteria;
  extraOperations?: IItemListOperation<GQL.FindPerformersQueryResult>[];
}

const PerformerList: React.FC<{
  performers: GQL.PerformerDataFragment[];
  filter: ListFilterModel;
  selectedIds: Set<string>;
  onSelectChange: (id: string, selected: boolean, shiftKey: boolean) => void;
  extraCriteria?: IPerformerCardExtraCriteria;
  onSort?: (value: string) => void;
}> = PatchComponent(
  "PerformerList",
  ({
    performers,
    filter,
    selectedIds,
    onSelectChange,
    extraCriteria,
    onSort,
  }) => {
    const canModify = useCanModify();
    const activeSortColumn = sortFieldToColumn(
      performerSortColumnMap,
      filter.sortBy
    );

    const displaySortDirection =
      activeSortColumn === "age"
        ? filter.sortDirection === GQL.SortDirectionEnum.Asc
          ? GQL.SortDirectionEnum.Desc
          : GQL.SortDirectionEnum.Asc
        : filter.sortDirection;

    if (performers.length === 0 && filter.displayMode !== DisplayMode.Tagger) {
      return null;
    }

    if (filter.displayMode === DisplayMode.Grid) {
      return (
        <PerformerCardGrid
          performers={performers}
          zoomIndex={filter.zoomIndex}
          selectedIds={selectedIds}
          onSelectChange={onSelectChange}
          extraCriteria={extraCriteria}
        />
      );
    }
    if (filter.displayMode === DisplayMode.List) {
      return (
        <PerformerListTable
          performers={performers}
          selectedIds={selectedIds}
          onSelectChange={onSelectChange}
          extraCriteria={extraCriteria}
          onSort={onSort}
          sortBy={activeSortColumn}
          sortDirection={displaySortDirection}
        />
      );
    }
    if (canModify && filter.displayMode === DisplayMode.Tagger) {
      return <PerformerTagger performers={performers} />;
    }

    return null;
  }
);

const PerformerFilterSidebarSections = PatchContainerComponent(
  "FilteredPerformerList.SidebarSections"
);

const SidebarContent: React.FC<{
  filter: ListFilterModel;
  setFilter: (filter: ListFilterModel) => void;
  filterHook?: (filter: ListFilterModel) => ListFilterModel;
  view?: View;
  sidebarOpen: boolean;
  onClose?: () => void;
  showEditFilter: (editingCriterion?: string | Criterion) => void;
  count?: number;
  focus?: ReturnType<typeof useFocus>;
}> = ({
  filter,
  setFilter,
  filterHook,
  view,
  showEditFilter,
  sidebarOpen,
  onClose,
  count,
  focus,
}) => {
  const showResultsId =
    count !== undefined ? "actions.show_count_results" : "actions.show_results";

  const AgeCriterionOption = PerformerListFilterOptions.criterionOptions.find(
    (c) => c.type === "age"
  );

  return (
    <>
      <FilteredSidebarHeader
        sidebarOpen={sidebarOpen}
        showEditFilter={showEditFilter}
        filter={filter}
        setFilter={setFilter}
        view={view}
        focus={focus}
      />

      <PerformerFilterSidebarSections>
        <SidebarTagsFilter
          filter={filter}
          setFilter={setFilter}
          filterHook={filterHook}
        />
        <SidebarRatingFilter filter={filter} setFilter={setFilter} />
        <SidebarBooleanFilter
          title={<FormattedMessage id="favourite" />}
          data-type={FavoritePerformerCriterionOption.type}
          option={FavoritePerformerCriterionOption}
          filter={filter}
          setFilter={setFilter}
          sectionID="favourite"
        />
        <SidebarOptionFilter
          title={<FormattedMessage id="gender" />}
          option={GenderCriterionOption}
          filter={filter}
          setFilter={setFilter}
          sectionID="gender"
        />
        <SidebarAgeFilter
          title={<FormattedMessage id="age" />}
          option={AgeCriterionOption!}
          filter={filter}
          setFilter={setFilter}
          sectionID="age"
        />
      </PerformerFilterSidebarSections>

      <div className="sidebar-footer">
        <Button className="sidebar-close-button" onClick={onClose}>
          <FormattedMessage id={showResultsId} values={{ count }} />
        </Button>
      </div>
    </>
  );
};

function useViewRandom(
  filter: ListFilterModel,
  count: number,
  studioScope?: GQL.StudioScopeInput
) {
  const history = useHistory();

  const viewRandom = useCallback(async () => {
    // query for a random performer
    if (count === 0) {
      return;
    }

    const index = Math.floor(Math.random() * count);
    const filterCopy = cloneDeep(filter);
    filterCopy.itemsPerPage = 1;
    filterCopy.currentPage = index + 1;
    const singleResult = await queryFindPerformers(filterCopy, studioScope);
    if (singleResult.data.findPerformers.performers.length === 1) {
      const { id } = singleResult.data.findPerformers.performers[0];
      // navigate to the image player page
      history.push(`/performers/${id}`);
    }
  }, [history, filter, count, studioScope]);

  return viewRandom;
}

function useAddKeybinds(
  filter: ListFilterModel,
  count: number,
  studioScope?: GQL.StudioScopeInput
) {
  const viewRandom = useViewRandom(filter, count, studioScope);

  useEffect(() => {
    Mousetrap.bind("p r", () => {
      viewRandom();
    });

    return () => {
      Mousetrap.unbind("p r");
    };
  }, [viewRandom]);
}

export const FilteredPerformerList = PatchComponent(
  "FilteredPerformerList",
  (props: IPerformerList) => {
    const intl = useIntl();
    const history = useHistory();

    const searchFocus = useFocus();

    const {
      filterHook,
      view,
      studioScope,
      alterQuery,
      extraCriteria,
      extraOperations = [],
    } = props;

    const countFilters = makeCountFilters(extraCriteria);

    // States
    const {
      showSidebar,
      setShowSidebar,
      sectionOpen,
      setSectionOpen,
      loading: sidebarStateLoading,
    } = useSidebarState(view);

    const { filterState, queryResult, modalState, listSelect, showEditFilter } =
      useFilteredItemList({
        filterStateProps: {
          filterMode: GQL.FilterMode.Performers,
          view,
          useURL: alterQuery,
        },
        queryResultProps: {
          useResult: (filter) =>
            useFindPerformers(filter, studioScope, countFilters),
          getCount: (r) => r.data?.findPerformers.count ?? 0,
          getItems: (r) => r.data?.findPerformers.performers ?? [],
          filterHook,
        },
      });

    const { filter, setFilter } = filterState;

    const onSort = useCallback(
      (value: string) => {
        const backendField = performerColumnSortMap[value] ?? value;
        if (filter.sortBy === backendField) {
          setFilter(filter.toggleSortDirection());
        } else {
          const newFilter = filter.setSortBy(backendField);
          // birthdate is inversely related to age; default Desc so
          // youngest-first (Asc in the age column display)
          newFilter.sortDirection =
            value === "age"
              ? GQL.SortDirectionEnum.Desc
              : GQL.SortDirectionEnum.Asc;
          setFilter(newFilter);
        }
      },
      [filter, setFilter]
    );

    const { effectiveFilter, result, cachedResult, items, totalCount } =
      queryResult;

    const {
      selectedIds,
      selectedItems,
      onSelectChange,
      onSelectAll,
      onSelectNone,
      onInvertSelection,
      hasSelection,
    } = listSelect;

    const { modal, showModal, closeModal } = modalState;

    // Utility hooks
    const { setPage, removeCriterion, clearAllCriteria } = useFilterOperations({
      filter,
      setFilter,
    });

    useAddKeybinds(effectiveFilter, totalCount, studioScope);
    useFilteredSidebarKeybinds({
      showSidebar,
      setShowSidebar,
    });

    useListOperationShortcuts({ hasSelection, onEdit, onDelete });

    const onCloseEditDelete = useCloseEditDelete({
      closeModal,
      onSelectNone,
      result,
    });

    const viewRandom = useViewRandom(effectiveFilter, totalCount, studioScope);

    function onExport(all: boolean) {
      showModal(
        <ExportDialog
          exportInput={{
            performers: {
              ids: Array.from(selectedIds.values()),
              all,
            },
          }}
          onClose={() => closeModal()}
        />
      );
    }

    function onEdit() {
      if (listSelect.allResults?.blocks()) return;
      showModal(
        <EditPerformersDialog
          selected={selectedItems}
          onClose={onCloseEditDelete}
        />
      );
    }

    function onDelete() {
      showModal(
        <DeleteEntityDialog
          selected={selectedItems}
          onClose={onCloseEditDelete}
          singularEntity={intl.formatMessage({ id: "performer" })}
          pluralEntity={intl.formatMessage({ id: "performers" })}
          destroyMutation={usePerformersDestroy}
        />
      );
    }

    function onMerge() {
      if (listSelect.allResults?.blocks()) return;
      showModal(
        <PerformerMergeModal
          performers={selectedItems}
          onClose={(mergedId?: string) => {
            closeModal();
            if (mergedId) {
              history.push(`/performers/${mergedId}`);
            }
          }}
          show
        />
      );
    }

    const convertedExtraOperations: IListFilterOperation[] =
      extraOperations.map((o) => ({
        ...o,
        isDisplayed: o.isDisplayed
          ? () => o.isDisplayed!(result, filter, selectedIds)
          : undefined,
        onClick: () => {
          o.onClick(result, filter, selectedIds);
        },
      }));

    const otherOperations: IListFilterOperation[] = [
      ...convertedExtraOperations,
      {
        text: intl.formatMessage({ id: "actions.select_all" }),
        onClick: () => onSelectAll(),
        isDisplayed: () => totalCount > 0,
      },
      selectAllResultsOperation(intl, listSelect.allResults),
      {
        text: intl.formatMessage({ id: "actions.select_none" }),
        onClick: () => onSelectNone(),
        isDisplayed: () => hasSelection,
      },
      {
        text: intl.formatMessage({ id: "actions.invert_selection" }),
        onClick: () => onInvertSelection(),
        isDisplayed: () => totalCount > 0,
      },
      {
        text: intl.formatMessage({ id: "actions.open_random" }),
        onClick: viewRandom,
      },
      {
        text: `${intl.formatMessage({ id: "actions.merge" })}…`,
        requiredRole: GQL.RoleEnum.Modify,
        onClick: onMerge,
        disabledReason: listSelect.allResults?.blockedReason,
        isDisplayed: () => hasSelection,
      },
      {
        text: intl.formatMessage({ id: "actions.export" }),
        requiredRole: GQL.RoleEnum.Admin,
        onClick: () => onExport(false),
        isDisplayed: () => hasSelection,
      },
      {
        text: intl.formatMessage({ id: "actions.export_all" }),
        requiredRole: GQL.RoleEnum.Admin,
        onClick: () => onExport(true),
      },
    ];

    // render
    if (sidebarStateLoading) return null;

    const operations = (
      <ListOperations
        items={items.length}
        hasSelection={hasSelection}
        operations={otherOperations}
        onEdit={onEdit}
        onDelete={onDelete}
        operationsMenuClassName="gallery-list-operations-dropdown"
        editDisabledReason={listSelect.allResults?.blockedReason}
      />
    );

    return (
      <div
        className={cx("item-list-container gallery-list", {
          "hide-sidebar": !showSidebar,
        })}
      >
        {modal}

        <SidebarStateContext.Provider value={{ sectionOpen, setSectionOpen }}>
          <SidebarPane hideSidebar={!showSidebar}>
            <Sidebar hide={!showSidebar} onHide={() => setShowSidebar(false)}>
              <SidebarContent
                filter={filter}
                setFilter={setFilter}
                filterHook={filterHook}
                showEditFilter={showEditFilter}
                view={view}
                sidebarOpen={showSidebar}
                onClose={() => setShowSidebar(false)}
                count={cachedResult.loading ? undefined : totalCount}
                focus={searchFocus}
              />
            </Sidebar>
            <SidebarPaneContent
              onSidebarToggle={() => setShowSidebar(!showSidebar)}
            >
              <FilteredListToolbar
                filter={filter}
                listSelect={listSelect}
                setFilter={setFilter}
                showEditFilter={showEditFilter}
                onDelete={onDelete}
                onEdit={onEdit}
                operationComponent={operations}
                view={view}
                zoomable
              />

              <FilterTags
                view={view}
                criteria={filter.criteria}
                onEditCriterion={(c) => showEditFilter(c)}
                onRemoveCriterion={removeCriterion}
                onRemoveAll={clearAllCriteria}
              />

              <div className="pagination-index-container">
                <Pagination
                  currentPage={filter.currentPage}
                  itemsPerPage={filter.itemsPerPage}
                  totalItems={totalCount}
                  onChangePage={(page) => setFilter(filter.changePage(page))}
                />
                <PaginationIndex
                  loading={cachedResult.loading}
                  itemsPerPage={filter.itemsPerPage}
                  currentPage={filter.currentPage}
                  totalItems={totalCount}
                />
              </div>

              <LoadedContent loading={result.loading} error={result.error}>
                <PerformerList
                  filter={effectiveFilter}
                  performers={items}
                  selectedIds={selectedIds}
                  onSelectChange={onSelectChange}
                  extraCriteria={extraCriteria}
                  onSort={onSort}
                />
              </LoadedContent>

              {totalCount > filter.itemsPerPage && (
                <div className="pagination-footer-container">
                  <div className="pagination-footer">
                    <Pagination
                      itemsPerPage={filter.itemsPerPage}
                      currentPage={filter.currentPage}
                      totalItems={totalCount}
                      onChangePage={setPage}
                      pagePopupPlacement="top"
                    />
                  </div>
                </div>
              )}
            </SidebarPaneContent>
          </SidebarPane>
        </SidebarStateContext.Provider>
      </div>
    );
  }
);
