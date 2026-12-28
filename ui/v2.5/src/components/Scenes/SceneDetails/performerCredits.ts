import * as GQL from "src/core/generated-graphql";

// What one performer was in a scene, as the edit form holds it. A performer
// without an entry has an empty credit.
export interface IPerformerCreditValues {
  credited_as: string;
  role: string;
  // null: not said
  main: boolean | null;
  tag_ids: string[];
}

export type PerformerCredits = Record<string, IPerformerCreditValues>;

type SceneCredit = Pick<
  GQL.ScenePerformerCredit,
  "credited_as" | "role" | "main"
> & {
  performer: Pick<GQL.Performer, "id">;
  tags?: Pick<GQL.Tag, "id">[];
};

export function emptyCredit(): IPerformerCreditValues {
  return { credited_as: "", role: "", main: null, tag_ids: [] };
}

export function isEmptyCredit(c: IPerformerCreditValues | undefined) {
  return (
    !c ||
    (!c.credited_as.trim() &&
      !c.role.trim() &&
      c.main === null &&
      c.tag_ids.length === 0)
  );
}

// creditsFromScene keeps only the credits that say something, so a form that
// isn't touched compares equal to the one it started from.
export function creditsFromScene(
  credits: SceneCredit[] | undefined | null
): PerformerCredits {
  const ret: PerformerCredits = {};
  for (const c of credits ?? []) {
    const values = {
      credited_as: c.credited_as ?? "",
      role: c.role ?? "",
      main: c.main ?? null,
      tag_ids: (c.tags ?? []).map((t) => t.id),
    };
    if (!isEmptyCredit(values)) {
      ret[c.performer.id] = values;
    }
  }
  return ret;
}

// setCredit returns credits with the performer's credit replaced. An empty one
// is removed.
export function setCredit(
  credits: PerformerCredits,
  performerID: string,
  values: IPerformerCreditValues
): PerformerCredits {
  const ret = { ...credits };
  if (isEmptyCredit(values)) {
    delete ret[performerID];
  } else {
    ret[performerID] = values;
  }
  return ret;
}

// keepCredits drops the credits of performers who are no longer in the form.
export function keepCredits(
  credits: PerformerCredits,
  performerIDs: string[]
): PerformerCredits {
  const ret: PerformerCredits = {};
  for (const id of performerIDs) {
    if (credits[id]) ret[id] = credits[id];
  }
  return ret;
}

// creditsInput is the scene's whole performer list, in the form's order, each
// with its credit.
export function creditsInput(
  performerIDs: string[],
  credits: PerformerCredits
): GQL.ScenePerformerCreditInput[] {
  return performerIDs.map((id) => {
    const c = credits[id] ?? emptyCredit();
    return {
      performer_id: id,
      credited_as: c.credited_as.trim() || null,
      role: c.role.trim() || null,
      main: c.main,
      tag_ids: c.tag_ids,
    };
  });
}

// creditedAs returns the name the performer was credited under in the scene,
// if it isn't their own.
export function creditedAs(
  credits:
    | { performer: Pick<GQL.Performer, "id">; credited_as?: string | null }[]
    | undefined,
  performer: Pick<GQL.Performer, "id" | "name">
): string | undefined {
  const c = credits?.find((cc) => cc.performer.id === performer.id);
  const name = c?.credited_as?.trim();
  if (!name || name === performer.name) return;
  return name;
}
