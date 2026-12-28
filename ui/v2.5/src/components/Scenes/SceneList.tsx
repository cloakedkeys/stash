import { Criterion } from "src/models/list-filter/criteria/criterion";
import { useListOperationShortcuts } from "../List/keyboardShortcuts";
import { useToast } from "src/hooks/Toast";
import { useCanModify } from "src/hooks/CurrentUser";
import React, { useCallback, useEffect, useMemo } from "react";
import cloneDeep from "lodash-es/cloneDeep";
import { FormattedMessage, useIntl } from "react-intl";
import { useHistory, useLocation } from "react-router-dom";
import Mousetrap from "mousetrap";
import * as GQL from "src/core/generated-graphql";
import { queryFindScenes, useFindScenes } from "src/core/StashService";
import { ListFilterModel } from "src/models/list-filter/filter";
import { DisplayMode } from "src/models/list-filter/types";
import { Tagger } from "../Tagger/scenes/SceneTagger";
import { GroupSceneNumbers } from "../Groups/GroupDetails/GroupSceneNumbers";
import { IPlaySceneOptions, SceneQueue } from "src/models/sceneQueue";
import { SceneWallPanel } from "./SceneWallPanel";
import { SceneListTable } from "./SceneListTable";
import { reverseMap, sortFieldToColumn } from "src/utils/data";
import { EditScenesDialog } from "./EditScenesDialog";
import { DeleteScenesDialog } from "./DeleteScenesDialog";
import { GenerateDialog } from "../Dialogs/GenerateDialog";
import { ExportDialog } from "../Shared/ExportDialog";
import { SceneCardGrid } from "./SceneCardGrid";
import { TaggerContext } from "../Tagger/context";
import { IdentifyDialog } from "../Dialogs/IdentifyDialog/IdentifyDialog";
import { useConfigurationContext } from "src/hooks/Config";
import { SceneMergeModal } from "./SceneMergeDialog";
import { objectTitle } from "src/core/files";
import TextUtils from "src/utils/text";
import { View } from "../List/views";
import { FileSize } from "../Shared/FileSize";
import { LoadedContent } from "../List/PagedList";
import { useCloseEditDelete, useFilterOperations } from "../List/util";
import {
  IListFilterOperation,
  ListOperations,
} from "../List/ListOperationButtons";
import { useFilteredItemList } from "../List/ItemList";
import {
  Sidebar,
  SidebarPane,
  SidebarPaneContent,
  SidebarStateContext,
  useSidebarState,
} from "../Shared/Sidebar";
import { SidebarPerformersFilter } from "../List/Filters/PerformersFilter";
import { SidebarStudiosFilter } from "../List/Filters/StudiosFilter";
import { SidebarTagsFilter } from "../List/Filters/TagsFilter";
import cx from "classnames";
import { SidebarRatingFilter } from "../List/Filters/RatingFilter";
import { OrganizedCriterionOption } from "src/models/list-filter/criteria/organized";
import { HasMarkersCriterionOption } from "src/models/list-filter/criteria/has-markers";
import { SidebarBooleanFilter } from "../List/Filters/BooleanFilter";
import { PerformerAgeCriterionOption } from "src/models/list-filter/scenes";
import { SidebarDuplicateFilter } from "../List/Filters/DuplicateFilter";
import { SidebarAgeFilter } from "../List/Filters/SidebarAgeFilter";
import { SidebarDurationFilter } from "../List/Filters/SidebarDurationFilter";
import {
  FilteredSidebarHeader,
  useFilteredSidebarKeybinds,
} from "../List/Filters/FilterSidebar";
import { PatchComponent, PatchContainerComponent } from "src/patch";
import { Pagination, PaginationIndex } from "../List/Pagination";
import { Button } from "react-bootstrap";
import useFocus from "src/utils/focus";
import { useZoomKeybinds } from "../List/ZoomSlider";
import {
  FilteredListToolbar,
  IItemListOperation,
} from "../List/FilteredListToolbar";
import { FilterTags } from "../List/FilterTags";
import { SidebarFolderFilter } from "../List/Filters/FolderFilter";
import { useSetWatchLater } from "./watchLater";
import { selectAllResultsOperation } from "../List/selectAllResults";
import { StashBoxChangesDialog } from "../Tagger/scenes/StashBoxChangesDialog";

function renderMetadataByline(result: GQL.FindScenesQueryResult) {
  const duration = result?.data?.findScenes?.duration;
  const size = result?.data?.findScenes?.filesize;

  if (!duration && !size) {
    return;
  }

  const separator = duration && size ? " - " : "";

  return (
    <span className="scenes-stats">
      &nbsp;(
      {duration ? (
        <span className="scenes-duration">
          {TextUtils.secondsAsTimeString(duration, 3)}
        </span>
      ) : undefined}
      {separator}
      {size ? (
        <span className="scenes-size">
          <FileSize size={size} />
        </span>
      ) : undefined}
      )
    </span>
  );
}

function usePlayScene() {
  const history = useHistory();

  const { configuration: config } = useConfigurationContext();
  const cont = config?.interface.continuePlaylistDefault ?? false;
  const autoPlay = config?.interface.autostartVideoOnPlaySelected ?? false;

  const playScene = useCallback(
    (queue: SceneQueue, sceneID: string, options?: IPlaySceneOptions) => {
      history.push(
        queue.makeLink(sceneID, { autoPlay, continue: cont, ...options })
      );
    },
    [history, cont, autoPlay]
  );

  return playScene;
}

function usePlaySelected(selectedIds: Set<string>) {
  const playScene = usePlayScene();

  const playSelected = useCallback(() => {
    // populate queue and go to first scene
    const sceneIDs = Array.from(selectedIds.values());
    const queue = SceneQueue.fromSceneIDList(sceneIDs);

    playScene(queue, sceneIDs[0]);
  }, [selectedIds, playScene]);

  return playSelected;
}

function usePlayFirst() {
  const playScene = usePlayScene();

  const playFirst = useCallback(
    (queue: SceneQueue, sceneID: string, index: number) => {
      // populate queue and go to first scene
      playScene(queue, sceneID, { sceneIndex: index });
    },
    [playScene]
  );

  return playFirst;
}

function usePlayRandom(filter: ListFilterModel, count: number) {
  const playScene = usePlayScene();

  const playRandom = useCallback(async () => {
    // query for a random scene
    if (count === 0) {
      return;
    }

    const pages = Math.ceil(count / filter.itemsPerPage);
    const page = Math.floor(Math.random() * pages) + 1;

    const indexMax = Math.min(filter.itemsPerPage, count);
    const index = Math.floor(Math.random() * indexMax);
    const filterCopy = cloneDeep(filter);
    filterCopy.currentPage = page;
    filterCopy.sortBy = "random";
    const queryResults = await queryFindScenes(filterCopy);
    const scene = queryResults.data.findScenes.scenes[index];
    if (scene) {
      // navigate to the image player page
      const queue = SceneQueue.fromListFilterModel(filterCopy);
      playScene(queue, scene.id, { sceneIndex: index });
    }
  }, [filter, count, playScene]);

  return playRandom;
}

function useAddKeybinds(filter: ListFilterModel, count: number) {
  const playRandom = usePlayRandom(filter, count);

  useEffect(() => {
    Mousetrap.bind("p r", () => {
      playRandom();
    });

    return () => {
      Mousetrap.unbind("p r");
    };
  }, [playRandom]);
}

// list table columns whose sort field has a different name
const sceneColumnSortMap: Record<string, string> = {
  scene_code: "code",
};
const sceneSortColumnMap = reverseMap(sceneColumnSortMap);

const SceneList: React.FC<{
  scenes: GQL.SlimSceneDataFragment[];
  filter: ListFilterModel;
  selectedIds: Set<string>;
  onSelectChange: (id: string, selected: boolean, shiftKey: boolean) => void;
  fromGroupId?: string;
  onSort?: (value: string) => void;
  onMove?: (srcIds: string[], targetId: string, after: boolean) => void;
}> = PatchComponent(
  "SceneList",
  ({
    scenes,
    filter,
    selectedIds,
    onSelectChange,
    fromGroupId,
    onSort,
    onMove,
  }) => {
    const canModify = useCanModify();
    const activeSortColumn = sortFieldToColumn(
      sceneSortColumnMap,
      filter.sortBy
    );

    const queue = useMemo(
      () => SceneQueue.fromListFilterModel(filter),
      [filter]
    );

    if (scenes.length === 0 && filter.displayMode !== DisplayMode.Tagger) {
      return null;
    }

    if (filter.displayMode === DisplayMode.Grid) {
      return (
        <SceneCardGrid
          scenes={scenes}
          queue={queue}
          zoomIndex={filter.zoomIndex}
          selectedIds={selectedIds}
          onSelectChange={onSelectChange}
          fromGroupId={fromGroupId}
          showLastPlayed={filter.sortBy === "last_played_at"}
          onMove={canModify ? onMove : undefined}
        />
      );
    }
    if (filter.displayMode === DisplayMode.List) {
      return (
        <SceneListTable
          scenes={scenes}
          queue={queue}
          selectedIds={selectedIds}
          onSelectChange={onSelectChange}
          onSort={onSort}
          sortBy={activeSortColumn}
          sortDirection={filter.sortDirection}
        />
      );
    }
    if (filter.displayMode === DisplayMode.Wall) {
      return (
        <SceneWallPanel
          scenes={scenes}
          sceneQueue={queue}
          zoomIndex={filter.zoomIndex}
          selectedIds={selectedIds}
          onSelectChange={onSelectChange}
        />
      );
    }
    if (canModify && filter.displayMode === DisplayMode.Tagger) {
      return (
        <Tagger
          scenes={scenes}
          queue={queue}
          selectedIds={selectedIds}
          onSelectChange={onSelectChange}
        />
      );
    }

    return null;
  }
);

const ScenesFilterSidebarSections = PatchContainerComponent(
  "FilteredSceneList.SidebarSections"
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

  const hideStudios = view === View.StudioScenes;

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

      <ScenesFilterSidebarSections>
        {!hideStudios && (
          <SidebarStudiosFilter
            filter={filter}
            setFilter={setFilter}
            filterHook={filterHook}
          />
        )}
        <SidebarPerformersFilter
          filter={filter}
          setFilter={setFilter}
          filterHook={filterHook}
        />
        <SidebarTagsFilter
          filter={filter}
          setFilter={setFilter}
          filterHook={filterHook}
        />
        <SidebarRatingFilter filter={filter} setFilter={setFilter} />
        <SidebarDurationFilter filter={filter} setFilter={setFilter} />
        <SidebarFolderFilter
          text={<FormattedMessage id="folder" />}
          filter={filter}
          setFilter={setFilter}
          sectionID="folder"
        />
        <SidebarBooleanFilter
          title={<FormattedMessage id="hasMarkers" />}
          data-type={HasMarkersCriterionOption.type}
          option={HasMarkersCriterionOption}
          filter={filter}
          setFilter={setFilter}
          sectionID="hasMarkers"
        />
        <SidebarBooleanFilter
          title={<FormattedMessage id="organized" />}
          data-type={OrganizedCriterionOption.type}
          option={OrganizedCriterionOption}
          filter={filter}
          setFilter={setFilter}
          sectionID="organized"
        />
        <SidebarDuplicateFilter
          title={<FormattedMessage id="duplicated" />}
          filter={filter}
          setFilter={setFilter}
          sectionID="duplicated"
        />
        <SidebarAgeFilter
          title={<FormattedMessage id="performer_age" />}
          option={PerformerAgeCriterionOption}
          filter={filter}
          setFilter={setFilter}
          sectionID="performer_age"
        />
      </ScenesFilterSidebarSections>

      <div className="sidebar-footer">
        <Button className="sidebar-close-button" onClick={onClose}>
          <FormattedMessage id={showResultsId} values={{ count }} />
        </Button>
      </div>
    </>
  );
};

interface IFilteredScenes {
  manualSortBy?: string;
  onMove?: (
    srcIds: string[],
    targetId: string,
    after: boolean,
    direction: GQL.SortDirectionEnum
  ) => Promise<void>;
  extraOperations?: IItemListOperation<GQL.FindScenesQueryResult>[];
  filterHook?: (filter: ListFilterModel) => ListFilterModel;
  defaultSort?: string;
  defaultSortDir?: GQL.SortDirectionEnum;
  view?: View;
  alterQuery?: boolean;
  fromGroupId?: string;
}

export const FilteredSceneList = PatchComponent(
  "FilteredSceneList",
  (props: IFilteredScenes) => {
    const intl = useIntl();
    const Toast = useToast();
    const canModify = useCanModify();
    const history = useHistory();
    const location = useLocation();

    const searchFocus = useFocus();

    const {
      filterHook,
      defaultSort,
      defaultSortDir,
      view,
      alterQuery,
      fromGroupId,
      extraOperations = [],
      manualSortBy,
      onMove,
    } = props;

    // States
    const {
      showSidebar,
      setShowSidebar,
      loading: sidebarStateLoading,
      sectionOpen,
      setSectionOpen,
    } = useSidebarState(view);

    const { filterState, queryResult, modalState, listSelect, showEditFilter } =
      useFilteredItemList({
        filterStateProps: {
          filterMode: GQL.FilterMode.Scenes,
          defaultSort,
          defaultSortDir,
          view,
          useURL: alterQuery,
        },
        queryResultProps: {
          useResult: useFindScenes,
          getCount: (r) => r.data?.findScenes.count ?? 0,
          getItems: (r) => r.data?.findScenes.scenes ?? [],
          filterHook,
        },
      });

    const { filter, setFilter } = filterState;

    const onSort = useCallback(
      (value: string) => {
        const backendField = sceneColumnSortMap[value] ?? value;
        if (filter.sortBy === backendField) {
          setFilter(filter.toggleSortDirection());
        } else {
          const newFilter = filter.setSortBy(backendField);
          newFilter.sortDirection = GQL.SortDirectionEnum.Asc;
          setFilter(newFilter);
        }
      },
      [filter, setFilter]
    );

    const { effectiveFilter, result, cachedResult, items, totalCount } =
      queryResult;
    const canMove = canModify && manualSortBy && filter.sortBy === manualSortBy;
    async function moveScenes(
      srcIds: string[],
      targetId: string,
      after: boolean
    ) {
      if (!canMove || !onMove) return;
      try {
        await onMove(srcIds, targetId, after, filter.sortDirection);
        await result.refetch();
      } catch (e) {
        Toast.error(e);
      }
    }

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

    useAddKeybinds(effectiveFilter, totalCount);
    useFilteredSidebarKeybinds({
      showSidebar,
      setShowSidebar,
    });

    const onCloseEditDelete = useCloseEditDelete({
      closeModal,
      onSelectNone,
      result,
    });

    const onEdit = useCallback(() => {
      if (listSelect.allResults?.blocks()) return;
      showModal(
        <EditScenesDialog
          selected={selectedItems}
          onClose={onCloseEditDelete}
        />
      );
    }, [showModal, selectedItems, onCloseEditDelete, listSelect.allResults]);

    const onDelete = useCallback(() => {
      if (listSelect.allResults?.blocks()) return;
      showModal(
        <DeleteScenesDialog
          selected={selectedItems}
          onClose={onCloseEditDelete}
        />
      );
    }, [showModal, selectedItems, onCloseEditDelete, listSelect.allResults]);

    useListOperationShortcuts({ hasSelection, onEdit, onDelete });

    useZoomKeybinds({
      zoomIndex: filter.zoomIndex,
      onChangeZoom: (zoom) => setFilter(filter.setZoom(zoom)),
    });

    const metadataByline = useMemo(() => {
      if (cachedResult.loading) return null;

      return renderMetadataByline(cachedResult) ?? null;
    }, [cachedResult]);

    const queue = useMemo(
      () => SceneQueue.fromListFilterModel(effectiveFilter),
      [effectiveFilter]
    );

    const playRandom = usePlayRandom(effectiveFilter, totalCount);
    const { configuration } = useConfigurationContext();
    const hasStashBox = !!configuration?.general?.stashBoxes.length;
    const playSelected = usePlaySelected(selectedIds);
    const setWatchLater = useSetWatchLater();
    const playFirst = usePlayFirst();

    function onCreateNew() {
      const queryParam = new URLSearchParams(location.search).get("q");
      let newPath = "/scenes/new";
      if (queryParam) {
        newPath += "?q=" + encodeURIComponent(queryParam);
      }
      history.push(newPath);
    }

    function onPlay() {
      if (items.length === 0) {
        return;
      }

      // if there are selected items, play those
      // so many ids don't fit into an address, but the filter does
      // (all of them, as they are still)
      const playFilter =
        listSelect.allResults?.idsOnly &&
        listSelect.allResults.isAllSelected &&
        !listSelect.allResults.hasChanged;
      if (hasSelection && !playFilter) {
        // nor do some of them, nor what changed meanwhile
        if (listSelect.allResults?.blocks()) return;
        playSelected();
        return;
      }

      // otherwise, play the first item in the list
      const sceneID = items[0].id;
      playFirst(queue, sceneID, 0);
    }

    function onExport(all: boolean) {
      showModal(
        <ExportDialog
          exportInput={{
            scenes: {
              ids: Array.from(selectedIds.values()),
              all: all,
            },
          }}
          onClose={() => closeModal()}
        />
      );
    }

    function onMerge() {
      if (listSelect.allResults?.blocks()) return;
      const selected =
        selectedItems.map((s) => {
          return {
            id: s.id,
            title: objectTitle(s),
          };
        }) ?? [];
      showModal(
        <SceneMergeModal
          scenes={selected}
          onClose={(mergedID?: string) => {
            closeModal();
            if (mergedID) {
              history.push(`/scenes/${mergedID}`);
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

    const otherOperations = [
      ...convertedExtraOperations,
      {
        text: intl.formatMessage({ id: "actions.play" }),
        onClick: () => onPlay(),
        isDisplayed: () => items.length > 0,
        className: "play-item",
      },
      {
        text: intl.formatMessage(
          { id: "actions.create_entity" },
          { entityType: intl.formatMessage({ id: "scene" }) }
        ),
        onClick: () => onCreateNew(),
        isDisplayed: () => !hasSelection,
        requiredRole: GQL.RoleEnum.Modify,
        className: "create-new-item",
      },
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
        text: intl.formatMessage({ id: "actions.play_random" }),
        onClick: playRandom,
        isDisplayed: () => totalCount > 1,
      },
      {
        text: intl.formatMessage({ id: "actions.watch_later" }),
        onClick: () => setWatchLater(Array.from(selectedIds.values()), true),
        isDisplayed: () => hasSelection,
      },
      {
        text: intl.formatMessage({ id: "actions.remove_watch_later" }),
        onClick: () => setWatchLater(Array.from(selectedIds.values()), false),
        isDisplayed: () => selectedItems.some((s) => s.watch_later_at),
      },
      {
        text: `${intl.formatMessage({ id: "actions.generate" })}…`,
        requiredRole: GQL.RoleEnum.Admin,
        onClick: () =>
          showModal(
            <GenerateDialog
              type="scene"
              selectedIds={Array.from(selectedIds.values())}
              onClose={() => closeModal()}
            />
          ),
        isDisplayed: () => hasSelection,
      },
      {
        text: `${intl.formatMessage({ id: "actions.identify" })}…`,
        requiredRole: GQL.RoleEnum.Admin,
        onClick: () =>
          showModal(
            <IdentifyDialog
              selectedIds={Array.from(selectedIds.values())}
              onClose={() => closeModal()}
            />
          ),
        isDisplayed: () => hasSelection,
      },
      {
        text: `${intl.formatMessage({ id: "component_tagger.changes.check_bulk" })}…`,
        requiredRole: GQL.RoleEnum.Modify,
        onClick: () =>
          showModal(
            <StashBoxChangesDialog
              titles={new Map(selectedItems.map((s) => [s.id, objectTitle(s)]))}
              onClose={() => closeModal()}
            />
          ),
        isDisplayed: () => hasSelection && hasStashBox,
      },
      {
        text: `${intl.formatMessage({ id: "actions.merge_metadata" })}…`,
        requiredRole: GQL.RoleEnum.Modify,
        onClick: () => onMerge(),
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
        onPlay={onPlay}
        operationsMenuClassName="scene-list-operations-dropdown"
        editDisabledReason={listSelect.allResults?.blockedReason}
        deleteDisabledReason={listSelect.allResults?.blockedReason}
      />
    );

    return (
      <TaggerContext>
        <div
          className={cx("item-list-container scene-list", {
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
                    metadataByline={metadataByline}
                  />
                </div>

                <GroupSceneNumbers
                  key={`${fromGroupId}-${filter.currentPage}`}
                  scenes={items}
                  groupId={fromGroupId}
                  onSaved={() => result.refetch()}
                >
                  <LoadedContent loading={result.loading} error={result.error}>
                    <SceneList
                      filter={effectiveFilter}
                      scenes={items}
                      selectedIds={selectedIds}
                      onSelectChange={onSelectChange}
                      fromGroupId={fromGroupId}
                      onSort={onSort}
                      onMove={canMove && onMove ? moveScenes : undefined}
                    />
                  </LoadedContent>
                </GroupSceneNumbers>

                {totalCount > filter.itemsPerPage && (
                  <div className="pagination-footer-container">
                    <div className="pagination-footer">
                      <Pagination
                        itemsPerPage={filter.itemsPerPage}
                        currentPage={filter.currentPage}
                        totalItems={totalCount}
                        metadataByline={metadataByline}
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
      </TaggerContext>
    );
  }
);

export default FilteredSceneList;
