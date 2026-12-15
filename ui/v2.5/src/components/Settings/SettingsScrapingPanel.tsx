import React, { PropsWithChildren, useMemo, useState } from "react";
import { FormattedMessage, useIntl } from "react-intl";
import { Button } from "react-bootstrap";
import {
  mutateReloadScrapers,
  useListGroupScrapers,
  useListPerformerScrapers,
  useListSceneScrapers,
  useListGalleryScrapers,
  useListImageScrapers,
  useListStoryScrapers,
  useScraperURLConflicts,
} from "src/core/StashService";
import * as GQL from "src/core/generated-graphql";
import {
  ConflictBadge,
  findConflicts,
  ScraperURLConflict,
} from "./ScraperURLConflicts";
import { scraperSiteLink } from "./scraperSiteLink";
import { useToast } from "src/hooks/Toast";
import { CollapseButton } from "../Shared/CollapseButton";
import { Icon } from "../Shared/Icon";
import { LoadingIndicator } from "../Shared/LoadingIndicator";
import { ScrapeType } from "src/core/generated-graphql";
import { SettingSection } from "./SettingSection";
import { BooleanSetting, StringListSetting, StringSetting } from "./Inputs";
import { useSettings } from "./context";
import { StashBoxSetting } from "./StashBoxConfiguration";
import { CDPPathSetting } from "./CDPPathSetting";
import { faSyncAlt } from "@fortawesome/free-solid-svg-icons";
import {
  AvailableScraperPackages,
  InstalledScraperPackages,
} from "./ScraperPackageManager";
import { ExternalLink } from "../Shared/ExternalLink";
import { ClearableInput } from "../Shared/ClearableInput";
import { Counter } from "../Shared/Counter";

const ScraperTable: React.FC<
  PropsWithChildren<{
    entityType: string;
    count?: number;
  }>
> = ({ entityType, count, children }) => {
  const intl = useIntl();

  const titleEl = useMemo(() => {
    const title = intl.formatMessage(
      { id: "config.scraping.entity_scrapers" },
      { entityType: intl.formatMessage({ id: entityType }) }
    );

    if (count) {
      return (
        <span>
          {title} <Counter count={count} />
        </span>
      );
    }

    return title;
  }, [count, entityType, intl]);

  return (
    <CollapseButton text={titleEl}>
      <table className="scraper-table">
        <thead>
          <tr>
            <th>
              <FormattedMessage id="name" />
            </th>
            <th>
              <FormattedMessage id="config.scraping.supported_types" />
            </th>
            <th>
              <FormattedMessage id="config.scraping.supported_urls" />
            </th>
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </CollapseButton>
  );
};

const ScrapeTypeList: React.FC<{
  types: ScrapeType[];
  entityType: string;
}> = ({ types, entityType }) => {
  const intl = useIntl();

  const typeStrings = useMemo(
    () =>
      types.map((t) => {
        switch (t) {
          case ScrapeType.Fragment:
            return intl.formatMessage(
              { id: "config.scraping.entity_metadata" },
              { entityType: intl.formatMessage({ id: entityType }) }
            );
          default:
            return t;
        }
      }),
    [types, entityType, intl]
  );

  return (
    <ul>
      {typeStrings.map((t) => (
        <li key={t}>{t}</li>
      ))}
    </ul>
  );
};

interface IURLList {
  scraperId: string;
  urls: string[];
  conflicts?: ScraperURLConflict[];
}

const URLList: React.FC<IURLList> = ({ scraperId, urls, conflicts }) => {
  const items = useMemo(() => {
    const ret = urls
      .slice()
      .sort()
      .map((u) => {
        const site = scraperSiteLink(u);
        const urlConflicts = findConflicts(conflicts, scraperId, u);

        return (
          <li key={u}>
            {site.href ? (
              <ExternalLink href={site.href}>{site.text}</ExternalLink>
            ) : (
              site.text
            )}
            {urlConflicts && <ConflictBadge conflicts={urlConflicts} />}
          </li>
        );
      });

    return ret;
  }, [urls, conflicts, scraperId]);

  return <ul>{items}</ul>;
};

const ScraperTableRow: React.FC<{
  id: string;
  name: string;
  entityType: string;
  supportedScrapes: ScrapeType[];
  urls: string[];
  conflicts?: ScraperURLConflict[];
}> = ({ id, name, entityType, supportedScrapes, urls, conflicts }) => {
  return (
    <tr>
      <td>{name}</td>
      <td>
        <ScrapeTypeList types={supportedScrapes} entityType={entityType} />
      </td>
      <td>
        <URLList scraperId={id} urls={urls} conflicts={conflicts} />
      </td>
    </tr>
  );
};

function filterScraper(filter: string) {
  return (name: string, urls: string[] | undefined | null) => {
    if (!filter) return true;

    return (
      name.toLowerCase().includes(filter) ||
      urls?.some((url) => url.toLowerCase().includes(filter))
    );
  };
}

const ScrapersSection: React.FC = () => {
  const Toast = useToast();
  const intl = useIntl();

  const [filter, setFilter] = useState("");

  const { data: performerScrapers, loading: loadingPerformers } =
    useListPerformerScrapers();
  const { data: sceneScrapers, loading: loadingScenes } =
    useListSceneScrapers();
  const { data: galleryScrapers, loading: loadingGalleries } =
    useListGalleryScrapers();
  const { data: imageScrapers, loading: loadingImages } =
    useListImageScrapers();
  const { data: groupScrapers, loading: loadingGroups } =
    useListGroupScrapers();
  const { data: storyScrapers, loading: loadingStories } =
    useListStoryScrapers();
  const { data: conflictsData } = useScraperURLConflicts();

  const conflictsByType = useMemo(() => {
    const conflicts = conflictsData?.scraperURLConflicts ?? [];
    return {
      performers: conflicts.filter(
        (c) => c.type === GQL.ScrapeContentType.Performer
      ),
      scenes: conflicts.filter((c) => c.type === GQL.ScrapeContentType.Scene),
      galleries: conflicts.filter(
        (c) => c.type === GQL.ScrapeContentType.Gallery
      ),
      images: conflicts.filter((c) => c.type === GQL.ScrapeContentType.Image),
      groups: conflicts.filter((c) => c.type === GQL.ScrapeContentType.Group),
      stories: conflicts.filter((c) => c.type === GQL.ScrapeContentType.Story),
    };
  }, [conflictsData]);

  const filteredScrapers = useMemo(() => {
    const filterFn = filterScraper(filter.toLowerCase());
    return {
      performers: performerScrapers?.listScrapers.filter((s) =>
        filterFn(s.name, s.performer?.urls)
      ),
      scenes: sceneScrapers?.listScrapers.filter((s) =>
        filterFn(s.name, s.scene?.urls)
      ),
      galleries: galleryScrapers?.listScrapers.filter((s) =>
        filterFn(s.name, s.gallery?.urls)
      ),
      images: imageScrapers?.listScrapers.filter((s) =>
        filterFn(s.name, s.image?.urls)
      ),
      groups: groupScrapers?.listScrapers.filter((s) =>
        filterFn(s.name, s.group?.urls)
      ),
      stories: storyScrapers?.listScrapers.filter((s) =>
        filterFn(s.name, s.story?.urls)
      ),
    };
  }, [
    performerScrapers,
    sceneScrapers,
    galleryScrapers,
    imageScrapers,
    groupScrapers,
    storyScrapers,
    filter,
  ]);

  async function onReloadScrapers() {
    try {
      await mutateReloadScrapers();
    } catch (e) {
      Toast.error(e);
    }
  }

  if (
    loadingScenes ||
    loadingGalleries ||
    loadingPerformers ||
    loadingGroups ||
    loadingImages ||
    loadingStories
  )
    return (
      <SettingSection headingID="config.scraping.scrapers">
        <LoadingIndicator />
      </SettingSection>
    );

  return (
    <SettingSection headingID="config.scraping.scrapers">
      <div className="content scraper-toolbar">
        <ClearableInput
          placeholder={`${intl.formatMessage({ id: "filter" })}...`}
          value={filter}
          setValue={(v) => setFilter(v)}
        />

        <Button onClick={() => onReloadScrapers()}>
          <span className="fa-icon">
            <Icon icon={faSyncAlt} />
          </span>
          <span>
            <FormattedMessage id="actions.reload_scrapers" />
          </span>
        </Button>
      </div>

      <div className="content">
        {!!filteredScrapers.scenes?.length && (
          <ScraperTable
            entityType="scene"
            count={filteredScrapers.scenes?.length}
          >
            {filteredScrapers.scenes?.map((scraper) => (
              <ScraperTableRow
                key={scraper.id}
                id={scraper.id}
                name={scraper.name}
                entityType="scene"
                supportedScrapes={scraper.scene?.supported_scrapes ?? []}
                urls={scraper.scene?.urls ?? []}
                conflicts={conflictsByType.scenes}
              />
            ))}
          </ScraperTable>
        )}

        {!!filteredScrapers.galleries?.length && (
          <ScraperTable
            entityType="gallery"
            count={filteredScrapers.galleries?.length}
          >
            {filteredScrapers.galleries?.map((scraper) => (
              <ScraperTableRow
                key={scraper.id}
                id={scraper.id}
                name={scraper.name}
                entityType="gallery"
                supportedScrapes={scraper.gallery?.supported_scrapes ?? []}
                urls={scraper.gallery?.urls ?? []}
                conflicts={conflictsByType.galleries}
              />
            ))}
          </ScraperTable>
        )}

        {!!filteredScrapers.images?.length && (
          <ScraperTable
            entityType="image"
            count={filteredScrapers.images?.length}
          >
            {filteredScrapers.images?.map((scraper) => (
              <ScraperTableRow
                key={scraper.id}
                id={scraper.id}
                name={scraper.name}
                entityType="image"
                supportedScrapes={scraper.image?.supported_scrapes ?? []}
                urls={scraper.image?.urls ?? []}
                conflicts={conflictsByType.images}
              />
            ))}
          </ScraperTable>
        )}

        {!!filteredScrapers.performers?.length && (
          <ScraperTable
            entityType="performer"
            count={filteredScrapers.performers?.length}
          >
            {filteredScrapers.performers?.map((scraper) => (
              <ScraperTableRow
                key={scraper.id}
                id={scraper.id}
                name={scraper.name}
                entityType="performer"
                supportedScrapes={scraper.performer?.supported_scrapes ?? []}
                urls={scraper.performer?.urls ?? []}
                conflicts={conflictsByType.performers}
              />
            ))}
          </ScraperTable>
        )}

        {!!filteredScrapers.groups?.length && (
          <ScraperTable
            entityType="group"
            count={filteredScrapers.groups?.length}
          >
            {filteredScrapers.groups?.map((scraper) => (
              <ScraperTableRow
                key={scraper.id}
                id={scraper.id}
                name={scraper.name}
                entityType="group"
                supportedScrapes={scraper.group?.supported_scrapes ?? []}
                urls={scraper.group?.urls ?? []}
                conflicts={conflictsByType.groups}
              />
            ))}
          </ScraperTable>
        )}

        {!!filteredScrapers.stories?.length && (
          <ScraperTable
            entityType="story"
            count={filteredScrapers.stories?.length}
          >
            {filteredScrapers.stories?.map((scraper) => (
              <ScraperTableRow
                key={scraper.id}
                id={scraper.id}
                name={scraper.name}
                entityType="story"
                supportedScrapes={scraper.story?.supported_scrapes ?? []}
                urls={scraper.story?.urls ?? []}
                conflicts={conflictsByType.stories}
              />
            ))}
          </ScraperTable>
        )}
      </div>
    </SettingSection>
  );
};

export const SettingsScrapingPanel: React.FC = () => {
  const { general, scraping, loading, error, saveGeneral, saveScraping } =
    useSettings();

  if (error) return <h1>{error.message}</h1>;
  if (loading) return <LoadingIndicator />;

  return (
    <>
      <StashBoxSetting
        value={general.stashBoxes ?? []}
        onChange={(v) => saveGeneral({ stashBoxes: v })}
      />

      <SettingSection headingID="config.general.scraping">
        <StringSetting
          id="scraperUserAgent"
          headingID="config.general.scraper_user_agent"
          subHeadingID="config.general.scraper_user_agent_desc"
          value={scraping.scraperUserAgent ?? undefined}
          onChange={(v) => saveScraping({ scraperUserAgent: v })}
        />

        <CDPPathSetting
          value={scraping.scraperCDPPath ?? undefined}
          onChange={(v) => saveScraping({ scraperCDPPath: v })}
        />

        <BooleanSetting
          id="scraper-cert-check"
          headingID="config.general.check_for_insecure_certificates"
          subHeadingID="config.general.check_for_insecure_certificates_desc"
          checked={scraping.scraperCertCheck ?? undefined}
          onChange={(v) => saveScraping({ scraperCertCheck: v })}
        />

        <StringListSetting
          id="excluded-tag-patterns"
          headingID="config.scraping.excluded_tag_patterns_head"
          subHeadingID="config.scraping.excluded_tag_patterns_desc"
          value={scraping.excludeTagPatterns ?? undefined}
          onChange={(v) => saveScraping({ excludeTagPatterns: v })}
        />
      </SettingSection>

      <InstalledScraperPackages />
      <AvailableScraperPackages />

      <ScrapersSection />
    </>
  );
};
