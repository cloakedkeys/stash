import { useCanAdminister } from "src/hooks/CurrentUser";
import React, { useEffect, useState, useMemo } from "react";
import { FormattedMessage, useIntl } from "react-intl";
import {
  Button,
  Dropdown,
  Form,
  Col,
  Row,
  ButtonGroup,
  SplitButton,
} from "react-bootstrap";
import Mousetrap from "mousetrap";
import cx from "classnames";
import * as GQL from "src/core/generated-graphql";
import * as yup from "yup";
import {
  getClient,
  queryScrapeScene,
  queryScrapeSceneURL,
  useListSceneScrapers,
  mutateReloadScrapers,
  queryScrapeSceneQueryFragment,
} from "src/core/StashService";
import { Icon } from "src/components/Shared/Icon";
import { LoadingIndicator } from "src/components/Shared/LoadingIndicator";
import { ImageInput } from "src/components/Shared/ImageInput";
import { useToast } from "src/hooks/Toast";
import ImageUtils from "src/utils/image";
import { addUpdateStashID, getStashIDs } from "src/utils/stashIds";
import { useFormik } from "formik";
import { Prompt } from "react-router-dom";
import { useConfigurationContext } from "src/hooks/Config";
import { IUIConfig } from "src/core/config";
import { IGroupEntry, SceneGroupTable } from "./SceneGroupTable";
import {
  faSearch,
  faPlus,
  faArrowsRotate,
  faCameraRotate,
  faUser,
} from "@fortawesome/free-solid-svg-icons";
import { objectTitle } from "src/core/files";
import { galleryTitle } from "src/core/galleries";
import { lazyComponent } from "src/utils/lazyComponent";
import { sceneAgeFromDate } from "src/utils/scene";
import isEqual from "lodash-es/isEqual";
import {
  yupDateString,
  yupFormikValidate,
  yupUniqueStringList,
} from "src/utils/yup";
import {
  Performer,
  PerformerSelect,
} from "src/components/Performers/PerformerSelect";
import { formikUtils } from "src/utils/form";
import {
  VoiceActorSelect,
  VoiceActorOption,
} from "src/components/VoiceActors/VoiceActorSelect";
import { Studio, StudioSelect } from "src/components/Studios/StudioSelect";
import { Gallery, GallerySelect } from "src/components/Galleries/GallerySelect";
import { Group } from "src/components/Groups/GroupSelect";
import { useTagsEdit } from "src/hooks/tagsEdit";
import { useInitialState } from "src/hooks/state";
import { ScraperMenu } from "src/components/Shared/ScraperMenu";
import StashBoxIDSearchModal from "src/components/Shared/StashBoxIDSearchModal";
import {
  CustomFieldsInput,
  formatCustomFieldInput,
} from "src/components/Shared/CustomFields";
import { SceneFileRangeFields } from "./SceneFileRange";
import cloneDeep from "lodash-es/cloneDeep";
import xor from "lodash-es/xor";
import { sceneLockableFields } from "src/components/Scenes/lockableFields";
import { usePerformerPictureFromFrame } from "./usePerformerPictureFromFrame";
import { SceneNotDuplicateOf } from "src/components/SceneDuplicateChecker/NotDuplicates";
import { SceneRejectedMatches } from "src/components/Tagger/scenes/RejectedMatches";
import { ScenePerformerCredits } from "./ScenePerformerCredits";
import {
  creditsFromScene,
  creditsInput,
  keepCredits,
  PerformerCredits,
} from "./performerCredits";

const SceneScrapeDialog = lazyComponent(() => import("./SceneScrapeDialog"));
const SceneQueryModal = lazyComponent(() => import("./SceneQueryModal"));

interface IProps {
  scene: Partial<GQL.SceneDataFragment>;
  initialCoverImage?: string;
  isNew?: boolean;
  isVisible: boolean;
  onGenerateThumbFromCurrent?: () => Promise<void>;
  onGenerateThumbDefault?: () => Promise<void>;
  onSubmit: (input: GQL.SceneCreateInput, andNew?: boolean) => Promise<void>;
  onDelete?: () => void;
}

export const SceneEditPanel: React.FC<IProps> = ({
  scene,
  initialCoverImage,
  isNew = false,
  isVisible,
  onGenerateThumbFromCurrent,
  onGenerateThumbDefault,
  onSubmit,
  onDelete,
}) => {
  const intl = useIntl();
  const isAdmin = useCanAdminister();
  const Toast = useToast();

  const [galleries, setGalleries] = useState<Gallery[]>([]);
  const [performers, setPerformers, setInitialPerformers] = useInitialState<
    Performer[]
  >(scene.performers ?? []);
  // the performers in the form, which may not be saved yet
  const performerPicture = usePerformerPictureFromFrame(performers);
  const [voiceActors, setVoiceActors, setInitialVoiceActors] = useInitialState<
    VoiceActorOption[]
  >(scene.voice_actors ?? []);
  useEffect(() => {
    setInitialVoiceActors(scene.voice_actors ?? []);
  }, [scene.voice_actors, setInitialVoiceActors]);
  const [groups, setGroups] = useState<Group[]>([]);
  const [studio, setStudio] = useState<Studio | null>(null);

  const Scrapers = useListSceneScrapers();

  const fragmentScrapers: GQL.Scraper[] = useMemo(() => {
    return (
      Scrapers?.data?.listScrapers?.filter((s) =>
        s.scene?.supported_scrapes.includes(GQL.ScrapeType.Fragment)
      ) ?? []
    );
  }, [Scrapers.data?.listScrapers]);

  const queryableScrapers: GQL.Scraper[] = useMemo(() => {
    return (
      Scrapers?.data?.listScrapers?.filter((s) =>
        s.scene?.supported_scrapes.includes(GQL.ScrapeType.Name)
      ) ?? []
    );
  }, [Scrapers.data?.listScrapers]);

  const [scraper, setScraper] = useState<GQL.ScraperSourceInput>();
  const [isScraperQueryModalOpen, setIsScraperQueryModalOpen] =
    useState<boolean>(false);
  const [isStashIDSearchOpen, setIsStashIDSearchOpen] =
    useState<boolean>(false);
  const [scrapedScene, setScrapedScene] = useState<GQL.ScrapedScene | null>();
  const [endpoint, setEndpoint] = useState<string>();

  useEffect(() => {
    setGalleries(
      scene.galleries?.map((g) => ({
        id: g.id,
        title: galleryTitle(g),
        files: g.files,
        folder: g.folder,
      })) ?? []
    );
  }, [scene.galleries]);

  useEffect(() => {
    // Scene cache updates must not replace an unsaved performer selection.
    setInitialPerformers(scene.performers ?? []);
  }, [scene.performers, setInitialPerformers]);

  useEffect(() => {
    setGroups(scene.groups?.map((m) => m.group) ?? []);
  }, [scene.groups]);

  useEffect(() => {
    setStudio(scene.studio ?? null);
  }, [scene.studio]);

  const { configuration: stashConfig } = useConfigurationContext();

  // Network state
  const [isLoading, setIsLoading] = useState(false);
  // keep the form mounted while auto-saving so the scroll position stays
  const [isSaving, setIsSaving] = useState(false);

  const schema = yup.object({
    title: yup.string().ensure(),
    start_time: yup.number().nullable().optional(),
    end_time: yup.number().nullable().optional(),
    code: yup.string().ensure(),
    urls: yupUniqueStringList(intl),
    date: yupDateString(intl),
    production_date: yupDateString(intl),
    director: yup.string().ensure(),
    gallery_ids: yup.array(yup.string().required()).defined(),
    studio_id: yup.string().required().nullable(),
    voice_actor_ids: yup.array(yup.string().required()).defined(),
    performer_ids: yup.array(yup.string().required()).defined(),
    performer_credits: yup.mixed<PerformerCredits>().defined(),
    groups: yup
      .array(
        yup.object({
          group_id: yup.string().required(),
          scene_index: yup.number().integer().nullable().defined(),
        })
      )
      .defined(),
    tag_ids: yup.array(yup.string().required()).defined(),
    stash_ids: yup.mixed<GQL.StashIdInput[]>().defined(),
    details: yup.string().ensure(),
    cover_image: yup.string().nullable().optional(),
    custom_fields: yup.object().required().defined(),
    locked_fields: yup
      .array(yup.mixed<GQL.SceneLockableField>().required())
      .defined(),
  });

  const initialValues = useMemo(
    () => ({
      title: scene.title ?? "",
      start_time:
        scene.files?.length === 1 ? (scene.start_time ?? null) : undefined,
      end_time:
        scene.files?.length === 1 ? (scene.end_time ?? null) : undefined,
      code: scene.code ?? "",
      urls: scene.urls ?? [],
      date: scene.date ?? "",
      production_date: scene.production_date ?? "",
      director: scene.director ?? "",
      gallery_ids: (scene.galleries ?? []).map((g) => g.id),
      studio_id: scene.studio?.id ?? null,
      voice_actor_ids: (scene.voice_actors ?? []).map((p) => p.id),
      performer_ids: (scene.performers ?? []).map((p) => p.id),
      performer_credits: creditsFromScene(scene.performer_credits),
      groups: (scene.groups ?? []).map((m) => {
        return { group_id: m.group.id, scene_index: m.scene_index ?? null };
      }),
      tag_ids: (scene.tags ?? []).map((t) => t.id),
      stash_ids: getStashIDs(scene.stash_ids),
      details: scene.details ?? "",
      cover_image: initialCoverImage,
      custom_fields: cloneDeep(scene.custom_fields ?? {}),
      locked_fields: scene.locked_fields ?? [],
    }),
    [scene, initialCoverImage]
  );

  type InputValues = yup.InferType<typeof schema>;

  const [customFieldsError, setCustomFieldsError] = useState<string>();

  // the form's values as the scene input
  type SceneInput = Omit<InputValues, "performer_ids" | "performer_credits"> & {
    performer_ids?: string[];
    performer_credits?: GQL.ScenePerformerCreditInput[];
  };

  function getInput(values: InputValues): SceneInput {
    const { performer_credits, performer_ids, ...rest } = schema.cast(values);
    // performer_ids keeps the credits of the performers who stay, so the
    // credits are only sent when they were changed
    const performers = isEqual(
      performer_credits,
      initialValues.performer_credits
    )
      ? { performer_ids }
      : { performer_credits: creditsInput(performer_ids, performer_credits) };
    return {
      ...rest,
      ...performers,
      custom_fields: formatCustomFieldInput(isNew, values.custom_fields),
    };
  }

  function submit(values: InputValues) {
    onSave(getInput(values));
  }

  const formik = useFormik<InputValues>({
    initialValues,
    enableReinitialize: true,
    validate: yupFormikValidate(schema),
    onSubmit: submit,
  });

  const {
    tags,
    updateTagsStateFromScraper,
    resetTagsState,
    tagsControl,
    markTagsStateSaved,
  } = useTagsEdit(
    scene.tags,
    (ids) => formik.setFieldValue("tag_ids", ids),
    true
  );

  // auto-save only covers explicit selections, never a new scene
  const autoSaveEnabled =
    !isNew &&
    ((stashConfig?.ui as IUIConfig)?.autoSaveConfirmedFields ?? false);

  // Callers often set a field value and ask for a save in the same handler.
  // Submitting straight away can send the values from before that change,
  // so the save is only requested here and submitted after the next render.
  // A request made while a save is running waits for it instead of being
  // dropped.
  const [autoSavePending, setAutoSavePending] = useState(false);

  function autoSave() {
    if (autoSaveEnabled) {
      setAutoSavePending(true);
    }
  }

  // biome-ignore lint/correctness/useExhaustiveDependencies: only a new request or the end of a save should submit
  useEffect(() => {
    if (!autoSavePending || isSaving) return;
    setAutoSavePending(false);
    formik.submitForm();
  }, [autoSavePending, isSaving]);

  // save once focus leaves the field, so several picks in a row are one save
  function autoSaveField(field: keyof InputValues, control: React.ReactNode) {
    return (
      <div
        onBlur={(e) => {
          const next = e.relatedTarget as HTMLElement | null;
          // Save and Delete act on the form themselves
          if (
            e.currentTarget.contains(next) ||
            next?.closest(".edit-buttons")
          ) {
            return;
          }
          if (!isEqual(formik.values[field], formik.initialValues[field])) {
            autoSave();
          }
        }}
      >
        {control}
      </div>
    );
  }

  const coverImagePreview = useMemo(() => {
    const sceneImage = scene.paths?.screenshot;
    const formImage = formik.values.cover_image;
    if (formImage === null && sceneImage) {
      const sceneImageURL = new URL(sceneImage);
      sceneImageURL.searchParams.set("default", "true");
      return sceneImageURL.toString();
    } else if (formImage) {
      return formImage;
    }
    return sceneImage;
  }, [formik.values.cover_image, scene.paths?.screenshot]);

  const groupEntries = useMemo(() => {
    return formik.values.groups
      .map((m) => {
        return {
          group: groups.find((mm) => mm.id === m.group_id),
          scene_index: m.scene_index,
        };
      })
      .filter((m) => m.group !== undefined) as IGroupEntry[];
  }, [formik.values.groups, groups]);

  function onSetGalleries(items: Gallery[]) {
    setGalleries(items);
    formik.setFieldValue(
      "gallery_ids",
      items.map((i) => i.id)
    );
  }

  function onSetPerformers(items: Performer[]) {
    setPerformers(items);
    const ids = items.map((item) => item.id);
    formik.setFieldValue("performer_ids", ids);
    formik.setFieldValue(
      "performer_credits",
      keepCredits(formik.values.performer_credits, ids)
    );
  }

  // the tags on the scene's credits, so the pickers can show them by name
  const creditTags = useMemo(
    () => (scene.performer_credits ?? []).flatMap((c) => c.tags),
    [scene.performer_credits]
  );

  function onSetStudio(item: Studio | null) {
    setStudio(item);
    formik.setFieldValue("studio_id", item ? item.id : null);
  }

  useEffect(() => {
    if (isVisible) {
      Mousetrap.bind("s s", () => {
        if (formik.dirty) {
          formik.submitForm();
        }
      });
      Mousetrap.bind("d d", () => {
        if (onDelete) {
          onDelete();
        }
      });

      return () => {
        Mousetrap.unbind("s s");
        Mousetrap.unbind("d d");
      };
    }
  });

  function onSetGroups(items: Group[]) {
    setGroups(items);

    const existingGroups = formik.values.groups;

    const newGroups = items.map((m) => {
      const existing = existingGroups.find((mm) => mm.group_id === m.id);
      if (existing) {
        return existing;
      }

      return {
        group_id: m.id,
        scene_index: null,
      };
    });

    formik.setFieldValue("groups", newGroups);
  }

  async function onSave(input: SceneInput, andNew?: boolean) {
    if (autoSaveEnabled) {
      setIsSaving(true);
    } else {
      setIsLoading(true);
    }
    try {
      await onSubmit(input, andNew);
      markTagsStateSaved();
      setInitialPerformers(performers);
      setInitialVoiceActors(voiceActors);
      if (!autoSaveEnabled) {
        formik.resetForm();
      }
      if (andNew) {
        setGalleries(
          scene.galleries?.map((g) => ({
            id: g.id,
            title: galleryTitle(g),
            files: g.files,
            folder: g.folder,
          })) ?? []
        );
        const initialPerformers = scene.performers ?? [];
        setPerformers(initialPerformers);
        setInitialPerformers(initialPerformers);
        setVoiceActors(scene.voice_actors ?? []);
        setInitialVoiceActors(scene.voice_actors ?? []);
        setGroups(scene.groups?.map((m) => m.group) ?? []);
        setStudio(scene.studio ?? null);
        resetTagsState();
      }
    } catch (e) {
      Toast.error(e);
    }
    setIsSaving(false);
    setIsLoading(false);
  }

  async function onSaveAndNewClick() {
    onSave(getInput(formik.values), true);
  }

  const encodingImage = ImageUtils.usePasteImage(onImageLoad);

  function onImageLoad(imageData: string) {
    formik.setFieldValue("cover_image", imageData);
  }

  function onCoverImageChange(event: React.FormEvent<HTMLInputElement>) {
    ImageUtils.onImageChange(event, onImageLoad);
  }

  function onResetCover() {
    formik.setFieldValue("cover_image", null);
  }

  async function onScrapeClicked(s: GQL.ScraperSourceInput) {
    setIsLoading(true);
    try {
      const result = await queryScrapeScene(s, scene.id!);
      if (!result.data?.scrapeSingleScene?.length) {
        Toast.success("No scenes found");
        return;
      }
      // assume one returned scene
      setScrapedScene(result.data.scrapeSingleScene[0]);
      setEndpoint(s.stash_box_endpoint ?? undefined);
    } catch (e) {
      Toast.error(e);
    } finally {
      setIsLoading(false);
    }
  }

  async function scrapeFromQuery(
    s: GQL.ScraperSourceInput,
    fragment: GQL.ScrapedSceneDataFragment
  ) {
    setIsLoading(true);
    try {
      const input: GQL.ScrapedSceneInput = {
        date: fragment.date,
        production_date: fragment.production_date,
        code: fragment.code,
        details: fragment.details,
        director: fragment.director,
        remote_site_id: fragment.remote_site_id,
        title: fragment.title,
        urls: fragment.urls,
      };

      const result = await queryScrapeSceneQueryFragment(s, input);
      if (!result.data?.scrapeSingleScene?.length) {
        Toast.success("No scenes found");
        return;
      }
      // assume one returned scene
      setScrapedScene(result.data.scrapeSingleScene[0]);
    } catch (e) {
      Toast.error(e);
    } finally {
      setIsLoading(false);
    }
  }

  function onScrapeQueryClicked(s: GQL.ScraperSourceInput) {
    setScraper(s);
    setEndpoint(s.stash_box_endpoint ?? undefined);
    setIsScraperQueryModalOpen(true);
  }

  async function onReloadScrapers() {
    setIsLoading(true);
    try {
      await mutateReloadScrapers();
    } catch (e) {
      Toast.error(e);
    } finally {
      setIsLoading(false);
    }
  }

  async function onCopyFromLinkedGallery(id: string) {
    setIsLoading(true);
    try {
      const result = await getClient().query<GQL.FindGalleryQuery>({
        query: GQL.FindGalleryDocument,
        variables: { id },
        fetchPolicy: "network-only",
      });
      const source = result.data.findGallery;
      if (!source) return;

      setScrapedScene({
        title: source.title,
        code: source.code,
        date: source.date,
        details: source.details,
        director: source.photographer,
        urls: source.urls,
        studio: source.studio
          ? { stored_id: source.studio.id, name: source.studio.name }
          : null,
        performers: source.performers.map((p) => ({
          stored_id: p.id,
          name: p.name,
        })),
        tags: source.tags.map((t) => ({ stored_id: t.id, name: t.name })),
        image: source.paths.cover
          ? await ImageUtils.imageToDataURL(source.paths.cover)
          : undefined,
      });
    } catch (e) {
      Toast.error(e);
    } finally {
      setIsLoading(false);
    }
  }

  function onScrapeDialogClosed(sceneData?: GQL.ScrapedSceneDataFragment) {
    if (sceneData) {
      updateSceneFromScrapedScene(sceneData);
    }
    setScrapedScene(undefined);
  }

  // drops scraped values for locked fields so the dialog neither shows nor applies them
  function withoutLockedFields(scraped: GQL.ScrapedScene) {
    const ret = { ...scraped };
    for (const field of formik.values.locked_fields) {
      const key = sceneLockableFields[field].scrapedKey;
      if (key) Object.assign(ret, { [key]: null });
    }
    return ret;
  }

  function maybeRenderScrapeDialog() {
    if (!scrapedScene) {
      return;
    }

    const { performer_credits: _credits, ...values } = formik.values;
    const currentScene = {
      id: scene.id!,
      ...values,
    };

    if (!currentScene.cover_image) {
      currentScene.cover_image = scene.paths?.screenshot;
    }

    return (
      <SceneScrapeDialog
        scene={currentScene}
        sceneStudio={studio}
        sceneTags={tags}
        scenePerformers={performers}
        sceneGroups={groups}
        scraped={withoutLockedFields(scrapedScene)}
        endpoint={endpoint}
        onClose={(s) => onScrapeDialogClosed(s)}
      />
    );
  }

  function onSceneSelected(s: GQL.ScrapedSceneDataFragment) {
    if (!scraper) return;

    if (scraper?.stash_box_endpoint !== undefined) {
      // must be stash-box - assume full scene
      setScrapedScene(s);
    } else {
      // must be scraper
      scrapeFromQuery(scraper, s);
    }
  }

  const renderScrapeQueryModal = () => {
    if (!isScraperQueryModalOpen || !scraper) return;

    return (
      <SceneQueryModal
        scraper={scraper}
        onHide={() => setScraper(undefined)}
        onSelectScene={(s) => {
          setIsScraperQueryModalOpen(false);
          setScraper(undefined);
          onSceneSelected(s);
        }}
        name={formik.values.title || objectTitle(scene) || ""}
      />
    );
  };

  function urlScrapable(scrapedUrl: string): boolean {
    return (Scrapers?.data?.listScrapers ?? []).some((s) =>
      (s?.scene?.urls ?? []).some((u) => scrapedUrl.includes(u))
    );
  }

  function updateSceneFromScrapedScene(
    updatedScene: GQL.ScrapedSceneDataFragment
  ) {
    if (updatedScene.title) {
      formik.setFieldValue("title", updatedScene.title);
    }

    if (updatedScene.code) {
      formik.setFieldValue("code", updatedScene.code);
    }

    if (updatedScene.details) {
      formik.setFieldValue("details", updatedScene.details);
    }

    if (updatedScene.director) {
      formik.setFieldValue("director", updatedScene.director);
    }

    if (updatedScene.date) {
      formik.setFieldValue("date", updatedScene.date);
    }

    if (updatedScene.production_date) {
      formik.setFieldValue("production_date", updatedScene.production_date);
    }

    if (updatedScene.urls) {
      formik.setFieldValue("urls", updatedScene.urls);
    }

    if (updatedScene.studio?.stored_id) {
      onSetStudio({
        id: updatedScene.studio.stored_id,
        name: updatedScene.studio.name ?? "",
        aliases: [],
      });
    }

    if (updatedScene.performers && updatedScene.performers.length > 0) {
      const idPerfs = updatedScene.performers.filter((p) => {
        return p.stored_id !== undefined && p.stored_id !== null;
      });

      if (idPerfs.length > 0) {
        onSetPerformers(
          idPerfs.map((p) => {
            return {
              id: p.stored_id!,
              name: p.name ?? "",
              alias_list: [],
            };
          })
        );
      }
    }

    if (updatedScene.groups && updatedScene.groups.length > 0) {
      const idMovis = updatedScene.groups.filter((p) => {
        return p.stored_id !== undefined && p.stored_id !== null;
      });

      if (idMovis.length > 0) {
        onSetGroups(
          idMovis.map((p) => {
            return {
              id: p.stored_id!,
              name: p.name ?? "",
            };
          })
        );
      }
    }

    updateTagsStateFromScraper(updatedScene.tags ?? undefined);

    if (updatedScene.image) {
      // image is a base64 string
      formik.setFieldValue("cover_image", updatedScene.image);
    }

    if (updatedScene.remote_site_id && endpoint) {
      let found = false;
      formik.setFieldValue(
        "stash_ids",
        formik.values.stash_ids.map((s) => {
          if (s.endpoint === endpoint) {
            found = true;
            return {
              endpoint,
              stash_id: updatedScene.remote_site_id,
              updated_at: new Date().toISOString(),
            };
          }

          return s;
        })
      );

      if (!found) {
        formik.setFieldValue(
          "stash_ids",
          formik.values.stash_ids.concat({
            endpoint,
            stash_id: updatedScene.remote_site_id,
            updated_at: new Date().toISOString(),
          })
        );
      }
    }
  }

  async function onScrapeSceneURL(url: string) {
    if (!url) {
      return;
    }
    setIsLoading(true);
    try {
      const result = await queryScrapeSceneURL(url);
      if (!result.data?.scrapeSceneURL) {
        Toast.success("No scenes found");
        return;
      }
      setScrapedScene(result.data.scrapeSceneURL);
    } catch (e) {
      Toast.error(e);
    } finally {
      setIsLoading(false);
    }
  }

  function onStashIDSelected(item?: GQL.StashIdInput) {
    if (!item) return;
    formik.setFieldValue(
      "stash_ids",
      addUpdateStashID(formik.values.stash_ids, item)
    );
    autoSave();
  }

  const image = useMemo(() => {
    if (encodingImage) {
      return (
        <LoadingIndicator
          message={intl.formatMessage({ id: "actions.encoding_image" })}
        />
      );
    }

    if (coverImagePreview) {
      return (
        <img
          className="scene-cover"
          src={coverImagePreview}
          alt={intl.formatMessage({ id: "cover_image" })}
        />
      );
    }

    return <div></div>;
  }, [encodingImage, coverImagePreview, intl]);

  if (isLoading) return <LoadingIndicator />;

  const splitProps = {
    labelProps: {
      column: true,
      sm: 3,
    },
    fieldProps: {
      sm: 9,
    },
  };
  const fullWidthProps = {
    labelProps: {
      column: true,
      sm: 3,
      xl: 12,
    },
    fieldProps: {
      sm: 9,
      xl: 12,
    },
  };
  const urlProps = isNew
    ? splitProps
    : {
        labelProps: {
          column: true,
          md: 3,
          lg: 12,
        },
        fieldProps: {
          md: 9,
          lg: 12,
        },
      };
  const {
    renderField,
    renderInputField,
    renderDateField,
    renderURLListField,
    renderStashIDsField,
  } = formikUtils(intl, formik, splitProps);

  type FieldProps = Parameters<typeof renderField>[3];

  function isLocked(field: GQL.SceneLockableField) {
    return formik.values.locked_fields.includes(field);
  }

  // adds a lock toggle to the field, except on new scenes
  function lockProps(
    field: GQL.SceneLockableField,
    props?: FieldProps
  ): FieldProps {
    if (isNew) return props;

    const locked = isLocked(field);
    // edit form keys match the update input keys
    const key = sceneLockableFields[field].inputKey as keyof InputValues;
    // the server skips changes to a field that is locked before and after the
    // save, so a changed field that was locked must be saved before re-locking
    const changed =
      !isEqual(formik.values[key], initialValues[key]) ||
      (field === GQL.SceneLockableField.Performers &&
        !isEqual(
          formik.values.performer_credits,
          initialValues.performer_credits
        ));
    const relockBlocked =
      !locked && initialValues.locked_fields.includes(field) && changed;

    return {
      ...props,
      lock: {
        locked,
        disabled: relockBlocked,
        onToggle: () =>
          formik.setFieldValue(
            "locked_fields",
            xor(formik.values.locked_fields, [field])
          ),
      },
    };
  }

  function renderGalleriesField() {
    const title = intl.formatMessage({ id: "galleries" });
    const control = autoSaveField(
      "gallery_ids",
      <GallerySelect
        values={galleries}
        onSelect={(items) => onSetGalleries(items)}
        isMulti
      />
    );

    return renderField(
      "gallery_ids",
      title,
      control,
      lockProps(GQL.SceneLockableField.Galleries)
    );
  }

  function renderStudioField() {
    const title = intl.formatMessage({ id: "studio" });
    const control = autoSaveField(
      "studio_id",
      <StudioSelect
        onSelect={(items) => onSetStudio(items.length > 0 ? items[0] : null)}
        values={studio ? [studio] : []}
      />
    );

    return renderField(
      "studio_id",
      title,
      control,
      lockProps(GQL.SceneLockableField.Studio)
    );
  }

  function renderPerformersField() {
    const validateField = (field: string) => {
      try {
        return schema.validateSyncAt(field, formik.values);
      } catch (_e) {
        return undefined;
      }
    };

    const date = sceneAgeFromDate(
      validateField("production_date"),
      validateField("date")
    );

    const title = intl.formatMessage({ id: "performers" });
    const control = autoSaveField(
      "performer_ids",
      <>
        <PerformerSelect
          isMulti
          onSelect={onSetPerformers}
          values={performers}
          ageFromDate={date}
        />
        {autoSaveField(
          "performer_credits",
          <ScenePerformerCredits
            performers={performers}
            credits={formik.values.performer_credits}
            initialTags={creditTags}
            onChange={(c) => formik.setFieldValue("performer_credits", c)}
          />
        )}
      </>
    );

    return renderField(
      "performer_ids",
      title,
      control,
      lockProps(GQL.SceneLockableField.Performers, fullWidthProps)
    );
  }

  function onSetGroupEntries(input: IGroupEntry[]) {
    setGroups(input.map((m) => m.group));

    const newGroups = input.map((m) => ({
      group_id: m.group.id,
      scene_index: m.scene_index,
    }));

    formik.setFieldValue("groups", newGroups);
  }

  function renderGroupsField() {
    const title = intl.formatMessage({ id: "groups" });
    const control = autoSaveField(
      "groups",
      <SceneGroupTable value={groupEntries} onUpdate={onSetGroupEntries} />
    );

    return renderField(
      "groups",
      title,
      control,
      lockProps(GQL.SceneLockableField.Groups, fullWidthProps)
    );
  }

  function renderTagsField() {
    const title = intl.formatMessage({ id: "tags" });
    const control = autoSaveField(
      "tag_ids",
      tagsControl(GQL.TagObjectType.Scene)
    );

    return renderField(
      "tag_ids",
      title,
      control,
      lockProps(GQL.SceneLockableField.Tags, fullWidthProps)
    );
  }

  function renderDetailsField() {
    const props = {
      labelProps: {
        column: true,
        sm: 3,
        lg: 12,
      },
      fieldProps: {
        sm: 9,
        lg: 12,
      },
    };

    return renderInputField(
      "details",
      "textarea",
      "details",
      lockProps(GQL.SceneLockableField.Details, props)
    );
  }

  return (
    <div id="scene-edit-details">
      {/* a save started by leaving a field finishes after the page changes */}
      <Prompt
        when={formik.dirty && !isSaving}
        message={intl.formatMessage({ id: "dialogs.unsaved_changes" })}
      />

      {renderScrapeQueryModal()}
      {maybeRenderScrapeDialog()}
      {performerPicture.dialog}
      {isStashIDSearchOpen && (
        <StashBoxIDSearchModal
          entityType="scene"
          stashBoxes={stashConfig?.general.stashBoxes ?? []}
          excludedStashBoxEndpoints={formik.values.stash_ids.map(
            (s) => s.endpoint
          )}
          onSelectItem={(item) => {
            onStashIDSelected(item);
            setIsStashIDSearchOpen(false);
          }}
          initialQuery={scene.title ?? ""}
        />
      )}
      <Form noValidate onSubmit={formik.handleSubmit}>
        <Row className="form-container edit-buttons-container px-3 pt-3">
          <div className="edit-buttons mb-3 pl-0">
            {isNew ? (
              <SplitButton
                id="scene-save-split-button"
                className="edit-button"
                variant="primary"
                disabled={
                  isSaving ||
                  !isEqual(formik.errors, {}) ||
                  customFieldsError !== undefined
                }
                title={intl.formatMessage({ id: "actions.save" })}
                onClick={() => formik.submitForm()}
              >
                <Dropdown.Item onClick={() => onSaveAndNewClick()}>
                  <FormattedMessage id="actions.save_and_new" />
                </Dropdown.Item>
              </SplitButton>
            ) : (
              <Button
                className="edit-button"
                variant="primary"
                disabled={
                  (!isNew && !formik.dirty) ||
                  isSaving ||
                  !isEqual(formik.errors, {}) ||
                  customFieldsError !== undefined
                }
                onClick={() => formik.submitForm()}
              >
                <FormattedMessage id="actions.save" />
              </Button>
            )}
            {onDelete && (
              <Button
                className="edit-button"
                variant="danger"
                disabled={isSaving}
                onClick={() => onDelete()}
              >
                <FormattedMessage id="actions.delete" />
              </Button>
            )}
          </div>
          <div className="ml-auto text-right d-flex">
            {galleries.length > 0 && (
              <Dropdown className="mr-2">
                <Dropdown.Toggle>
                  <FormattedMessage id="actions.copy_from_linked_gallery" />
                </Dropdown.Toggle>
                <Dropdown.Menu>
                  {galleries.map((item) => (
                    <Dropdown.Item
                      key={item.id}
                      onClick={() => onCopyFromLinkedGallery(item.id)}
                    >
                      {galleryTitle(item) || item.id}
                    </Dropdown.Item>
                  ))}
                </Dropdown.Menu>
              </Dropdown>
            )}
            {!isNew && (
              <ButtonGroup className="scraper-group">
                <ScraperMenu
                  toggle={intl.formatMessage({ id: "actions.scrape_with" })}
                  stashBoxes={stashConfig?.general.stashBoxes ?? []}
                  scrapers={fragmentScrapers}
                  onScraperClicked={onScrapeClicked}
                  onReloadScrapers={onReloadScrapers}
                />
                <ScraperMenu
                  variant="secondary"
                  toggle={<Icon icon={faSearch} />}
                  stashBoxes={stashConfig?.general.stashBoxes ?? []}
                  scrapers={queryableScrapers}
                  onScraperClicked={onScrapeQueryClicked}
                  onReloadScrapers={onReloadScrapers}
                />
              </ButtonGroup>
            )}
          </div>
        </Row>
        <Row className={cx("form-container px-3", { saving: isSaving })}>
          <Col lg={7} xl={12}>
            {renderInputField(
              "title",
              "text",
              "title",
              lockProps(GQL.SceneLockableField.Title)
            )}
            {scene.files?.length === 1 && (
              <SceneFileRangeFields
                playerStartTime={scene.start_time}
                startTime={formik.values.start_time}
                endTime={formik.values.end_time}
                onStartTimeChange={(v) => formik.setFieldValue("start_time", v)}
                onEndTimeChange={(v) => formik.setFieldValue("end_time", v)}
              />
            )}
            {renderInputField(
              "code",
              "text",
              "scene_code",
              lockProps(GQL.SceneLockableField.Code)
            )}

            {renderURLListField(
              "urls",
              onScrapeSceneURL,
              urlScrapable,
              "urls",
              lockProps(GQL.SceneLockableField.Urls, urlProps)
            )}

            {renderDateField(
              "date",
              "date",
              lockProps(GQL.SceneLockableField.Date),
              autoSave
            )}
            {renderDateField(
              "production_date",
              "production_date",
              lockProps(GQL.SceneLockableField.ProductionDate),
              autoSave
            )}
            {renderInputField(
              "director",
              "text",
              "director",
              lockProps(GQL.SceneLockableField.Director)
            )}

            {renderGalleriesField()}
            {renderStudioField()}
            {renderPerformersField()}
            {renderField(
              "voice_actor_ids",
              intl.formatMessage({
                id: "voice_actors",
                defaultMessage: "Voice actors",
              }),
              autoSaveField(
                "voice_actor_ids",
                <VoiceActorSelect
                  values={voiceActors}
                  onSelect={(items) => {
                    setVoiceActors(items);
                    formik.setFieldValue(
                      "voice_actor_ids",
                      items.map((item) => item.id)
                    );
                  }}
                />
              ),
              fullWidthProps
            )}
            {renderGroupsField()}
            {renderTagsField()}

            {renderStashIDsField(
              "stash_ids",
              "scenes",
              "stash_ids",
              fullWidthProps,
              <Button
                variant="success"
                className="mr-2 py-0"
                onClick={() => setIsStashIDSearchOpen(true)}
                disabled={!stashConfig?.general.stashBoxes?.length}
                title={intl.formatMessage({ id: "actions.add_stash_id" })}
              >
                <Icon icon={faPlus} />
              </Button>
            )}
            {scene.id && <SceneRejectedMatches sceneID={scene.id} />}
            {scene.id && <SceneNotDuplicateOf sceneID={scene.id} />}
          </Col>
          <Col lg={5} xl={12}>
            {renderDetailsField()}
            <Form.Group controlId="cover_image">
              <Form.Label>
                <FormattedMessage id="cover_image" />
              </Form.Label>
              {image}
              <ImageInput
                isEditing
                onImageChange={onCoverImageChange}
                onImageURL={onImageLoad}
                // Generate-from-server actions require a saved scene, and
                // a frame for a performer's picture needs a video playing.
                extraActions={[
                  ...(!isNew && isAdmin
                    ? [
                        {
                          icon: faArrowsRotate,
                          labelId: "actions.generate_thumb_default",
                          onClick: () => onGenerateThumbDefault?.(),
                        },
                        {
                          icon: faCameraRotate,
                          labelId: "actions.generate_thumb_from_current",
                          onClick: () => onGenerateThumbFromCurrent?.(),
                        },
                      ]
                    : []),
                  ...(!isNew && !!scene.files?.length && performers.length > 0
                    ? [
                        {
                          icon: faUser,
                          labelId: "actions.set_as_performer_image",
                          onClick: performerPicture.capture,
                        },
                      ]
                    : []),
                ]}
                onReset={
                  formik.values.cover_image ||
                  (formik.values.cover_image !== null &&
                    scene.paths?.screenshot)
                    ? () => onResetCover()
                    : undefined
                }
              />
            </Form.Group>

            <CustomFieldsInput
              values={formik.values.custom_fields}
              onChange={(v) => formik.setFieldValue("custom_fields", v)}
              error={customFieldsError}
              setError={(e) => setCustomFieldsError(e)}
            />
          </Col>
        </Row>
      </Form>
    </div>
  );
};

export default SceneEditPanel;
