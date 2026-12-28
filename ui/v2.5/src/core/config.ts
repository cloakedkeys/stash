import { IntlShape } from "react-intl";
import { ITypename } from "src/utils/data";
import { ImageWallOptions } from "src/utils/imageWall";
import { RatingSystemOptions } from "src/utils/rating";
import { FilterMode, SortDirectionEnum } from "./generated-graphql";
import type { SavedFilterDataFragment } from "./generated-graphql";
import { View } from "src/components/List/views";
import { ITaggerConfig } from "src/components/Tagger/constants";

// NOTE: double capitals aren't converted correctly in the backend

export interface ISavedFilterRow extends ITypename {
  __typename: "SavedFilter";
  savedFilterId: number;
}

export interface IMessage {
  id: string;
  values: { [key: string]: string };
}

export interface ICustomFilter extends ITypename {
  __typename: "CustomFilter";
  message?: IMessage;
  title?: string;
  mode: FilterMode;
  sortBy: string;
  direction: SortDirectionEnum;
}

export type DefaultFilters = {
  [P in View]?: SavedFilterDataFragment;
};

export type FrontPageContent = ISavedFilterRow | ICustomFilter;

export interface ISavedFilterMenuItem {
  id: string;
  label: string;
  filterId: string;
  mode: FilterMode;
}

export const defaultMaxOptionsShown = 200;
export const defaultPreviewVolume = 25;

export interface IUIConfig {
  scrapeMergeDefaults?: Record<string, Record<string, boolean>>;
  // unknown to prevent direct access - use getFrontPageContent
  frontPageContent?: unknown;

  showChildTagContent?: boolean;
  showChildStudioContent?: boolean;
  showChildGroupContent?: boolean;
  showLinksOnPerformerCard?: boolean;
  // show a random one of the performer's images on each card
  performerCardRandomImage?: boolean;
  showTagCardOnHover?: boolean;

  showStudioText?: boolean;

  previewVolume?: number;

  abbreviateCounters?: boolean;

  // if true, the scene edit form saves when a changed selection field loses focus, or right after a stash ID or a calendar date is picked
  autoSaveConfirmedFields?: boolean;

  ratingSystemOptions?: RatingSystemOptions;

  // if true a background image will be display on header
  enableMovieBackgroundImage?: boolean;
  // if true a background image will be display on header
  enablePerformerBackgroundImage?: boolean;
  // if true a background image will be display on header
  enableStudioBackgroundImage?: boolean;
  // if true a background image will be display on header
  enableTagBackgroundImage?: boolean;
  // if true view expanded details compact
  compactExpandedDetails?: boolean;
  // if true show all content details by default
  showAllDetails?: boolean;

  // if true the chromecast option will enabled
  enableChromecast?: boolean;

  // if true the slideshow autostarts when opening a gallery's lightbox from the galleries page
  autostartGallerySlideshow?: boolean;

  // if true the fullscreen mobile media auto-rotate option will be disabled
  disableMobileMediaAutoRotateEnabled?: boolean;

  // if true markers with end times will display with a horizontal bar in the scene player
  showRangeMarkers?: boolean;
  // if true continue scene will always play from the beginning
  alwaysStartFromBeginning?: boolean;
  // if true enable activity tracking
  trackActivity?: boolean;
  // the minimum percentage of scene duration which a scene must be played
  // before the play count is incremented
  minimumPlayPercent?: number;

  showAbLoopControls?: boolean;
  // if true, opening a marker with an end time loops it. Needs showAbLoopControls
  loopMarkers?: boolean;

  // resolution and stream type automatically selected when streaming a scene.
  defaultStreamingResolution?: string;
  defaultStreamType?: string;

  // the language of the captions to turn on: a language code or "off". Empty
  // for the browser's language.
  captionLanguage?: string;

  // if true, deleting a scene from the scene player page loads the next scene
  // in the queue instead of returning to the previous page
  playNextOnDelete?: boolean;

  // maximum number of items to shown in the dropdown list - defaults to 200
  // upper limit of 1000
  maxOptionsShown?: number;
  // if true, tag pickers list the favourite tags first
  favoriteTagsFirst?: boolean;
  // the gender of new performers if none is given, one of GenderEnum
  defaultGender?: string;
  // if true, tag pickers group the tags by their parents
  groupTagsByParent?: boolean;

  imageWallOptions?: ImageWallOptions;

  lastNoteSeen?: number;

  // the name of the first tag of vrTagIds, for older versions
  vrTag?: string;
  // the VR button is shown for scenes with these tags or their sub-tags
  vrTagIds?: string[];
  // if set, VR scenes open in the VR player. The mode if the file doesn't say
  vrAutoType?: string;

  recentImageGalleries?: string[];
  pinnedScrapers?: string[];
  pinnedFilters?: Record<string, string[]>;
  savedFilterMenuItems?: ISavedFilterMenuItem[];
  tableColumns?: Record<string, string[]>;
  pinnedSortBy?: Record<string, string[]>;

  advancedMode?: boolean;

  taskDefaults?: Record<string, object>;

  // if true the auto tag confirmation warning is skipped
  disableAutoTagWarning?: boolean;

  defaultFilters?: DefaultFilters;

  taggerConfig?: ITaggerConfig;

  title?: string;
}

export function getFrontPageContent(
  ui: IUIConfig | undefined
): FrontPageContent[] | undefined {
  return ui?.frontPageContent as FrontPageContent[] | undefined;
}

function recentlyReleased(
  intl: IntlShape,
  mode: FilterMode,
  objectsID: string
): ICustomFilter {
  return {
    __typename: "CustomFilter",
    message: {
      id: "recently_released_objects",
      values: { objects: intl.formatMessage({ id: objectsID }) },
    },
    mode,
    sortBy: "date",
    direction: SortDirectionEnum.Desc,
  };
}

function recentlyAdded(
  intl: IntlShape,
  mode: FilterMode,
  objectsID: string
): ICustomFilter {
  return {
    __typename: "CustomFilter",
    message: {
      id: "recently_added_objects",
      values: { objects: intl.formatMessage({ id: objectsID }) },
    },
    mode,
    sortBy: "created_at",
    direction: SortDirectionEnum.Desc,
  };
}

// The sort key of the watch later list. A row with it only has the scenes that
// are on the list.
export const WATCH_LATER_SORT = "watch_later_at";

const watchLater: ICustomFilter = {
  __typename: "CustomFilter",
  message: { id: "watch_later", values: {} },
  mode: FilterMode.Scenes,
  sortBy: WATCH_LATER_SORT,
  direction: SortDirectionEnum.Asc,
};

export function generateDefaultFrontPageContent(intl: IntlShape) {
  return [
    recentlyReleased(intl, FilterMode.Scenes, "scenes"),
    recentlyAdded(intl, FilterMode.Studios, "studios"),
    recentlyReleased(intl, FilterMode.Groups, "groups"),
    recentlyAdded(intl, FilterMode.Performers, "performers"),
    recentlyReleased(intl, FilterMode.Galleries, "galleries"),
  ];
}

export function generatePremadeFrontPageContent(intl: IntlShape) {
  return [
    watchLater,
    recentlyReleased(intl, FilterMode.Scenes, "scenes"),
    recentlyAdded(intl, FilterMode.Scenes, "scenes"),
    recentlyReleased(intl, FilterMode.Galleries, "galleries"),
    recentlyAdded(intl, FilterMode.Galleries, "galleries"),
    recentlyReleased(intl, FilterMode.Audios, "audios"),
    recentlyAdded(intl, FilterMode.Audios, "audios"),
    recentlyAdded(intl, FilterMode.Images, "images"),
    recentlyReleased(intl, FilterMode.Groups, "groups"),
    recentlyAdded(intl, FilterMode.Groups, "groups"),
    recentlyAdded(intl, FilterMode.Studios, "studios"),
    recentlyAdded(intl, FilterMode.Performers, "performers"),
    recentlyAdded(intl, FilterMode.SceneMarkers, "markers"),
  ];
}
