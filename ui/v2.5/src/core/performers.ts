import { PerformersCriterion } from "src/models/list-filter/criteria/performers";
import * as GQL from "src/core/generated-graphql";
import { ListFilterModel } from "src/models/list-filter/filter";
import { stringToGender } from "src/utils/gender";
import { filterData } from "src/utils/data";
import { stringToCircumcised } from "src/utils/circumcised";
import { TagsCriterion } from "src/models/list-filter/criteria/tags";
import { PerformerCreditCriterion } from "src/models/list-filter/criteria/performer-credit";

// creditTags turns the scene list's tag condition into one on the performer's
// credit: the tags must be on what the performer was in the scene, or on the
// scene itself. Only a condition that needs all its tags, with no excluded
// tags and no sub-tags, can be turned; any other is left as it is.
export function creditTags(filter: ListFilterModel, performerID: string) {
  const index = filter.criteria.findIndex(
    (c) => c.criterionOption.type === "tags" && !c.filterGroup
  );
  if (index < 0) return filter;

  const tags = filter.criteria[index] as TagsCriterion;
  const ids = tags.value.items.map((t) => t.id);
  const all =
    tags.modifier === GQL.CriterionModifier.IncludesAll ||
    (tags.modifier === GQL.CriterionModifier.Includes && ids.length === 1);
  if (
    !ids.length ||
    !all ||
    tags.orEmpty ||
    tags.value.excluded.length > 0 ||
    (tags.value.depth ?? 0) !== 0
  ) {
    return filter;
  }

  const credit = new PerformerCreditCriterion();
  credit.value = {
    performer_ids: [performerID],
    tag_ids: ids,
    include_scene_tags: true,
  };
  filter.criteria.splice(index, 1, credit);
  return filter;
}

export const usePerformerFilterHook = (
  performer: GQL.PerformerDataFragment,
  // the tag filter is to apply to the performer, not to the scene
  tagsApplyToPerformer = false
) => {
  return (filter: ListFilterModel) => {
    const performerValue = {
      id: performer.id,
      label: performer.name ?? `Performer ${performer.id}`,
    };
    // if performers is already present, then we modify it, otherwise add
    let performerCriterion = filter.criteria.find((c) => {
      return c.criterionOption.type === "performers";
    }) as PerformersCriterion | undefined;

    if (performerCriterion) {
      if (
        performerCriterion.modifier === GQL.CriterionModifier.IncludesAll ||
        performerCriterion.modifier === GQL.CriterionModifier.Includes
      ) {
        // add the performer if not present
        if (
          !performerCriterion.value.items.find((p) => {
            return p.id === performer.id;
          })
        ) {
          performerCriterion.value.items.push(performerValue);
        }
      } else {
        // overwrite
        performerCriterion.value.items = [performerValue];
      }

      performerCriterion.modifier = GQL.CriterionModifier.IncludesAll;
    } else {
      performerCriterion = new PerformersCriterion();
      performerCriterion.value.items = [performerValue];
      performerCriterion.modifier = GQL.CriterionModifier.IncludesAll;
      filter.criteria.push(performerCriterion);
    }

    if (tagsApplyToPerformer) {
      return creditTags(filter, performer.id);
    }

    return filter;
  };
};

interface IPerformerFragment {
  name?: GQL.Maybe<string>;
  gender?: GQL.Maybe<GQL.GenderEnum>;
}

export function sortPerformers<T extends IPerformerFragment>(performers: T[]) {
  const ret = performers.slice();
  ret.sort((a, b) => {
    if (a.gender === b.gender) {
      // sort by name
      return (a.name ?? "").localeCompare(b.name ?? "");
    }

    // TODO - may want to customise gender order
    const genderOrder = [
      GQL.GenderEnum.Female,
      GQL.GenderEnum.TransgenderFemale,
      GQL.GenderEnum.Male,
      GQL.GenderEnum.TransgenderMale,
      GQL.GenderEnum.Intersex,
      GQL.GenderEnum.NonBinary,
    ];

    const aIndex = a.gender
      ? genderOrder.indexOf(a.gender)
      : genderOrder.length;
    const bIndex = b.gender
      ? genderOrder.indexOf(b.gender)
      : genderOrder.length;
    return aIndex - bIndex;
  });

  return ret;
}

export const scrapedPerformerToCreateInput = (
  toCreate: GQL.ScrapedPerformer,
  endpoint?: string
) => {
  const aliases =
    toCreate.alias_list ??
    toCreate.aliases
      ?.split(",")
      .map((a) => a.trim())
      .filter((a) => a) ??
    [];

  const input: GQL.PerformerCreateInput = {
    name: toCreate.name ?? "",
    gender: stringToGender(toCreate.gender),
    birthdate: toCreate.birthdate,
    disambiguation: toCreate.disambiguation,
    ethnicity: toCreate.ethnicity,
    country: toCreate.country,
    eye_color: toCreate.eye_color,
    height_cm: toCreate.height ? Number(toCreate.height) : undefined,
    measurements: toCreate.measurements,
    fake_tits: toCreate.fake_tits,
    career_start: toCreate.career_start,
    career_end: toCreate.career_end,
    tattoos: toCreate.tattoos,
    piercings: toCreate.piercings,
    alias_list: aliases,
    urls: toCreate.urls,
    tag_ids: filterData((toCreate.tags ?? []).map((t) => t.stored_id)),
    image:
      (toCreate.images ?? []).length > 0
        ? (toCreate.images ?? [])[0]
        : undefined,
    details: toCreate.details,
    death_date: toCreate.death_date,
    hair_color: toCreate.hair_color,
    weight: toCreate.weight ? Number(toCreate.weight) : undefined,
    penis_length: toCreate.penis_length
      ? Number(toCreate.penis_length)
      : undefined,
    circumcised: stringToCircumcised(toCreate.circumcised),
  };

  if (endpoint && toCreate.remote_site_id) {
    input.stash_ids = [
      {
        endpoint,
        stash_id: toCreate.remote_site_id,
      },
    ];
  }

  return input;
};
