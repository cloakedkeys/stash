import {
  faChevronDown,
  faChevronRight,
} from "@fortawesome/free-solid-svg-icons";
import React, { useId, useState } from "react";
import { Button, Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import { Icon } from "src/components/Shared/Icon";
import { Performer } from "src/components/Performers/PerformerSelect";
import { Tag, TagSelect } from "src/components/Tags/TagSelect";
import {
  emptyCredit,
  IPerformerCreditValues,
  PerformerCredits,
  setCredit,
} from "./performerCredits";

interface ICreditFieldsProps {
  performer: Performer;
  credit: IPerformerCreditValues;
  tags: Tag[];
  onChange: (credit: IPerformerCreditValues, tags?: Tag[]) => void;
}

// CreditFields is only shown for an open row, so the roles in use are only
// asked for then.
const CreditFields: React.FC<ICreditFieldsProps> = ({
  performer,
  credit,
  tags,
  onChange,
}) => {
  const intl = useIntl();
  const id = useId();
  const { data } = GQL.useScenePerformerRolesQuery();
  const roles = data?.scenePerformerRoles ?? [];
  const aliases = (performer.alias_list ?? []).filter(
    (a) => a !== performer.name
  );

  return (
    <div className="scene-performer-credit-fields">
      <Form.Group controlId={`${id}-credited-as`}>
        <Form.Label>
          {intl.formatMessage({ id: "performer_credit.credited_as" })}
        </Form.Label>
        <Form.Control
          className="text-input"
          list={aliases.length ? `${id}-aliases` : undefined}
          placeholder={performer.name}
          maxLength={255}
          value={credit.credited_as}
          onChange={(e) =>
            onChange({ ...credit, credited_as: e.currentTarget.value })
          }
        />
        {aliases.length > 0 && (
          <datalist id={`${id}-aliases`}>
            {aliases.map((a) => (
              <option key={a} value={a} />
            ))}
          </datalist>
        )}
      </Form.Group>
      <Form.Group controlId={`${id}-role`}>
        <Form.Label>
          {intl.formatMessage({ id: "performer_credit.role" })}
        </Form.Label>
        <Form.Control
          className="text-input"
          list={roles.length ? `${id}-roles` : undefined}
          maxLength={255}
          value={credit.role}
          onChange={(e) => onChange({ ...credit, role: e.currentTarget.value })}
        />
        {roles.length > 0 && (
          <datalist id={`${id}-roles`}>
            {roles.map((r) => (
              <option key={r} value={r} />
            ))}
          </datalist>
        )}
      </Form.Group>
      <Form.Check
        id={`${id}-main`}
        label={intl.formatMessage({ id: "performer_credit.main" })}
        checked={credit.main === true}
        // unticked is "not said", as for a performer who has no credit
        onChange={(e) =>
          onChange({ ...credit, main: e.currentTarget.checked ? true : null })
        }
      />
      <Form.Group>
        <Form.Label>
          {intl.formatMessage({ id: "performer_credit.tags" })}
        </Form.Label>
        <TagSelect
          isMulti
          values={tags}
          onSelect={(items) =>
            onChange({ ...credit, tag_ids: items.map((t) => t.id) }, items)
          }
        />
      </Form.Group>
    </div>
  );
};

interface IProps {
  performers: Performer[];
  credits: PerformerCredits;
  // the tags on the credits when the form was opened
  initialTags: Tag[];
  onChange: (credits: PerformerCredits) => void;
}

// ScenePerformerCredits shows a row for each performer in the form, which
// opens to edit what they were in the scene.
export const ScenePerformerCredits: React.FC<IProps> = ({
  performers,
  credits,
  initialTags,
  onChange,
}) => {
  const intl = useIntl();
  const [open, setOpen] = useState<string[]>([]);
  // tags chosen since, so the pickers can show them by name
  const [chosenTags, setChosenTags] = useState<Tag[]>([]);

  if (performers.length === 0) return null;

  function tagsFor(ids: string[]) {
    return ids
      .map(
        (id) =>
          chosenTags.find((t) => t.id === id) ??
          initialTags.find((t) => t.id === id)
      )
      .filter((t): t is Tag => !!t);
  }

  function summary(c: IPerformerCreditValues | undefined) {
    if (!c) return "";
    const parts: string[] = [];
    if (c.credited_as.trim()) {
      parts.push(
        intl.formatMessage(
          { id: "performer_credit.as" },
          { name: c.credited_as.trim() }
        )
      );
    }
    if (c.role.trim()) parts.push(c.role.trim());
    if (c.main) {
      parts.push(intl.formatMessage({ id: "performer_credit.main_role" }));
    }
    if (c.tag_ids.length) {
      parts.push(
        intl.formatList(
          tagsFor(c.tag_ids).map((t) => t.name),
          { type: "unit" }
        )
      );
    }
    return parts.join(" · ");
  }

  return (
    <div className="scene-performer-credits">
      {performers.map((p) => {
        const isOpen = open.includes(p.id);
        const credit = credits[p.id] ?? emptyCredit();
        const label = intl.formatMessage(
          { id: "performer_credit.edit" },
          { name: p.name }
        );
        return (
          <div key={p.id} className="scene-performer-credit">
            <Button
              variant="link"
              className="minimal scene-performer-credit-toggle"
              aria-expanded={isOpen}
              aria-label={label}
              title={label}
              onClick={() =>
                setOpen((o) =>
                  isOpen ? o.filter((id) => id !== p.id) : [...o, p.id]
                )
              }
            >
              <Icon icon={isOpen ? faChevronDown : faChevronRight} />
              <span className="scene-performer-credit-name">{p.name}</span>
              <span className="scene-performer-credit-summary">
                {summary(credits[p.id])}
              </span>
            </Button>
            {isOpen && (
              <CreditFields
                performer={p}
                credit={credit}
                tags={tagsFor(credit.tag_ids)}
                onChange={(c, tags) => {
                  if (tags) {
                    setChosenTags((prev) => [
                      ...prev.filter((t) => !tags.some((tt) => tt.id === t.id)),
                      ...tags,
                    ]);
                  }
                  onChange(setCredit(credits, p.id, c));
                }}
              />
            )}
          </div>
        );
      })}
    </div>
  );
};
