import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  OptionProps,
  components as reactSelectComponents,
  MultiValueGenericProps,
  SingleValueProps,
} from "react-select";
import cx from "classnames";

import * as GQL from "src/core/generated-graphql";
import {
  useTagCreate,
  useTagDestroy,
  queryFindTagsByIDForSelect,
  queryFindTagsByName,
  queryFindTagsForSelect,
} from "src/core/StashService";
import { useConfigurationContext } from "src/hooks/Config";
import { useIntl } from "react-intl";
import { defaultMaxOptionsShown } from "src/core/config";
import { ListFilterModel } from "src/models/list-filter/filter";
import {
  FilterSelectComponent,
  IFilterIDProps,
  IFilterProps,
  IFilterValueProps,
  Option as SelectOption,
  OptionList,
  toOption,
} from "../Shared/FilterSelect";
import { useCompare } from "src/hooks/state";
import { canCreateTag, favoritesFirst, mayMissExactTag } from "./tagPicker";
import { groupByParent } from "./tagGroups";
import { useTagPaste } from "./useTagPaste";
import { TagPopover } from "./TagPopover";
import { Placement } from "react-bootstrap/esm/Overlay";
import { sortByRelevance } from "src/utils/query";
import { PatchComponent, PatchFunction } from "src/patch";
import { isUUID } from "src/utils/stashIds";
import { filterByName, filterByStashID } from "src/models/list-filter/utils";

export type SelectObject = {
  id: string;
  name?: string | null;
  title?: string | null;
};

export type Tag = Pick<
  GQL.Tag,
  "id" | "name" | "sort_name" | "aliases" | "image_path" | "stash_ids"
> & {
  parents?: Pick<GQL.Tag, "id" | "name" | "sort_name">[];
};
type Option = SelectOption<Tag>;

type FindTagsResult = Awaited<
  ReturnType<typeof queryFindTagsForSelect>
>["data"]["findTags"]["tags"];

function sortTagsByRelevance(input: string, tags: FindTagsResult) {
  return sortByRelevance(
    input,
    tags,
    (t) => t.name,
    (t) => t.aliases
  );
}

const tagSelectSort = PatchFunction("TagSelect.sort", sortTagsByRelevance);

export type TagSelectProps = IFilterProps &
  IFilterValueProps<Tag> & {
    hoverPlacement?: Placement;
    hoverPlacementLabel?: Placement;
    excludeIds?: string[];
    /** what tags are chosen for. Leaves out tags that aren't meant for it. */
    forType?: GQL.TagObjectType;
    /** A name that can't be created, since the tag being edited will have it */
    reservedName?: string;
  };

const _TagSelect: React.FC<TagSelectProps> = (props) => {
  const [createTag] = useTagCreate();
  const [destroyTag] = useTagDestroy({ id: "" });

  const { configuration } = useConfigurationContext();
  const intl = useIntl();
  const maxOptionsShown =
    configuration?.ui.maxOptionsShown ?? defaultMaxOptionsShown;
  const defaultCreatable = !configuration?.interface.disableDropdownCreate.tag;
  const showFavoritesFirst = configuration?.ui.favoriteTagsFirst ?? false;
  const grouped = configuration?.ui.groupTagsByParent ?? false;
  const creatable = props.creatable ?? defaultCreatable;

  const exclude = useMemo(() => props.excludeIds ?? [], [props.excludeIds]);
  // tags which match the typed text but can't be chosen here
  const excludedMatches = useRef<Tag[]>([]);
  const lastRequest = useRef(0);

  const { onPaste, dialog } = useTagPaste({
    values: props.values,
    onSelect: props.onSelect,
    excludeIds: exclude,
    creatable,
    reservedName: props.reservedName,
    forType: props.forType,
  });

  function filterExcluded(tag: Tag) {
    // HACK - we should probably exclude these in the backend query, but
    // this will do in the short-term
    return !exclude.includes(tag.id.toString());
  }

  function toGroups(tags: Tag[], searching: boolean): OptionList<Tag> {
    type Item = OptionList<Tag>[number];
    return groupByParent(tags, searching).flatMap<Item>((g, i) => {
      const options = g.tags.map(toOption);
      // the first ones need no heading
      if (!g.parent && i === 0) return options;

      const label =
        g.parent?.name ?? intl.formatMessage({ id: "tags_without_parent" });
      return [{ label, options }];
    });
  }

  async function loadTags(input: string): Promise<OptionList<Tag>> {
    const request = ++lastRequest.current;
    const filter = new ListFilterModel(GQL.FilterMode.Tags);
    filter.currentPage = 1;
    filter.itemsPerPage = maxOptionsShown;
    // sorted by the server too, since it only sends the first tags. It sorts
    // equal ones by name.
    filter.sortBy = showFavoritesFirst ? "favorite" : "name";
    filter.sortDirection = showFavoritesFirst
      ? GQL.SortDirectionEnum.Desc
      : GQL.SortDirectionEnum.Asc;

    if (isUUID(input)) {
      filterByStashID(filter, input);

      const query = await queryFindTagsForSelect(filter, props.forType);
      const matches = query.data.findTags.tags.filter(filterExcluded);

      if (matches.length > 0) {
        // Matches found, return them immediately.
        return grouped ? toGroups(matches, true) : matches.map(toOption);
      }

      // If no stash_id matches found, continue with standard name/alias search.
      filter.criteria = []; // Clear stash_id criterion to search by name/alias below.
    }

    filter.searchTerm = input;

    const query = await queryFindTagsForSelect(filter, props.forType);
    let { tags } = query.data.findTags;
    if (mayMissExactTag(input, tags, maxOptionsShown)) {
      filter.searchTerm = "";
      filterByName(filter, input);
      const exact = (await queryFindTagsForSelect(filter, props.forType)).data
        .findTags.tags;
      tags = [...exact, ...tags.slice(0, tags.length - exact.length)];
    }

    // a hidden tag, or one meant for something else, isn't offered but
    // still has its name, so it mustn't be offered for creating either
    const unusable =
      props.forType && input.trim()
        ? (await queryFindTagsByName(input.trim())).data.findTags.tags
        : [];

    const ret = tags.filter(filterExcluded);
    // an answer to an older text can come later
    if (request === lastRequest.current) {
      excludedMatches.current = [
        ...tags.filter((t) => !filterExcluded(t)),
        ...unusable,
      ];
    }

    const sorted = tagSelectSort(input, ret);
    const ordered = showFavoritesFirst ? favoritesFirst(input, sorted) : sorted;
    return grouped ? toGroups(ordered, !!input) : ordered.map(toOption);
  }

  const TagOption: React.FC<OptionProps<Option, boolean>> = (optionProps) => {
    let thisOptionProps = optionProps;

    const { object } = optionProps.data;

    const { name } = object;

    // if name does not match the input value but an alias does, show the alias
    const { inputValue } = optionProps.selectProps;
    let alias: string | undefined = "";
    if (!name.toLowerCase().includes(inputValue.toLowerCase())) {
      alias = object.aliases?.find((a) =>
        a.toLowerCase().includes(inputValue.toLowerCase())
      );
    }

    // the heading of the group has it already
    const parents = !grouped && object.parents?.map((p) => p.name).join(", ");

    thisOptionProps = {
      ...optionProps,
      children: (
        <TagPopover id={object.id} placement={props.hoverPlacement ?? "right"}>
          <span className="react-select-image-option">
            {/* the following code causes re-rendering issues when selecting tags */}
            {/* <TagPopover
              id={object.id}
              placement={props.hoverPlacement}
              target={targetRef}
            >
              <a
                href={`/tags/${object.id}`}
                target="_blank"
                rel="noreferrer"
                className="tag-select-image-link"
              >
                <img
                  className="tag-select-image"
                  src={object.image_path ?? ""}
                  loading="lazy"
                />
              </a>
            </TagPopover> */}
            <span>{name}</span>
            {alias && <span className="alias">&nbsp;({alias})</span>}
            {parents && <span className="tag-parents">{parents}</span>}
          </span>
        </TagPopover>
      ),
    };

    return <reactSelectComponents.Option {...thisOptionProps} />;
  };

  const TagMultiValueLabel: React.FC<
    MultiValueGenericProps<Option, boolean>
  > = (optionProps) => {
    let thisOptionProps = optionProps;

    const { object } = optionProps.data;

    thisOptionProps = {
      ...optionProps,
      children: (
        <TagPopover
          id={object.id}
          placement={props.hoverPlacementLabel ?? "top"}
        >
          <span>{object.name}</span>
        </TagPopover>
      ),
    };

    return <reactSelectComponents.MultiValueLabel {...thisOptionProps} />;
  };

  const TagValueLabel: React.FC<SingleValueProps<Option, boolean>> = (
    optionProps
  ) => {
    let thisOptionProps = optionProps;

    const { object } = optionProps.data;

    thisOptionProps = {
      ...optionProps,
      children: <>{object.name}</>,
    };

    return <reactSelectComponents.SingleValue {...thisOptionProps} />;
  };

  const onCreate = async (name: string) => {
    const result = await createTag({
      variables: { input: { name } },
    });
    return {
      value: result.data!.tagCreate!.id,
      item: result.data!.tagCreate!,
      message: "Created tag",
      undo: async () => {
        await destroyTag({ variables: { id: result.data!.tagCreate!.id } });
      },
    };
  };

  const getNamedObject = (id: string, name: string) => {
    return {
      id,
      name,
      aliases: [],
      stash_ids: [],
    };
  };

  const isValidNewOption = (
    inputValue: string,
    options: Tag[],
    chosen: Tag[]
  ) =>
    canCreateTag(
      inputValue,
      [...options, ...excludedMatches.current],
      // a single chosen tag stays in the list, so it can't be missed
      props.isMulti ? chosen : [],
      props.reservedName
    );

  return (
    <>
      <FilterSelectComponent<Tag, boolean>
        {...props}
        className={cx(
          "tag-select",
          {
            "tag-select-active": props.active,
          },
          props.className
        )}
        loadOptions={loadTags}
        getNamedObject={getNamedObject}
        isValidNewOption={isValidNewOption}
        components={{
          Option: TagOption,
          MultiValueLabel: TagMultiValueLabel,
          SingleValue: TagValueLabel,
        }}
        isMulti={props.isMulti ?? false}
        creatable={creatable}
        onPaste={props.isMulti ? onPaste : undefined}
        onCreate={onCreate}
        placeholder={
          props.noSelectionString ??
          intl.formatMessage(
            { id: "actions.select_entity" },
            {
              entityType: intl.formatMessage({
                id: props.isMulti ? "tags" : "tag",
              }),
            }
          )
        }
        closeMenuOnSelect={!props.isMulti}
      />
      {dialog}
    </>
  );
};

export const TagSelect = PatchComponent("TagSelect", _TagSelect);

const _TagIDSelect: React.FC<
  IFilterProps & IFilterIDProps<Tag> & Pick<TagSelectProps, "forType">
> = (props) => {
  const { ids, onSelect: onSelectValues } = props;

  const [values, setValues] = useState<Tag[]>([]);
  const idsChanged = useCompare(ids);

  function onSelect(items: Tag[]) {
    setValues(items);
    onSelectValues?.(items);
  }

  useEffect(() => {
    async function loadObjectsByID(idsToLoad: string[]): Promise<Tag[]> {
      const query = await queryFindTagsByIDForSelect(idsToLoad);
      const { tags: loadedTags } = query.data.findTags;

      return loadedTags;
    }

    if (!idsChanged) {
      return;
    }

    if (!ids || ids?.length === 0) {
      setValues([]);
      return;
    }

    // load the values if we have ids and they haven't been loaded yet
    const filteredValues = values.filter((v) => ids.includes(v.id.toString()));
    if (filteredValues.length === ids.length) {
      return;
    }

    const load = async () => {
      const items = await loadObjectsByID(ids);

      // #4684 - sort items by sort name/name
      const sortedItems = [...items];
      sortedItems.sort((a, b) => {
        const aName = a.sort_name || a.name;
        const bName = b.sort_name || b.name;

        if (aName && bName) {
          return aName.localeCompare(bName);
        }
        return 0;
      });

      setValues(sortedItems);
    };

    load();
  }, [ids, idsChanged, values]);

  return <TagSelect {...props} values={values} onSelect={onSelect} />;
};

export const TagIDSelect = PatchComponent("TagIDSelect", _TagIDSelect);
