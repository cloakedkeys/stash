import React from "react";
import { Button, Form } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import * as GQL from "src/core/generated-graphql";
import { tagColorProps } from "./tagColor";

// a color to start with, since the browser's control can't be empty
const firstColor = "#137cbd";

/** Chooses the color of a tag, or none. */
export const TagColorInput: React.FC<{
  value: string;
  onChange: (value: string) => void;
}> = ({ value, onChange }) => {
  const intl = useIntl();
  return (
    <div className="d-flex align-items-center">
      <Form.Control
        type="color"
        className="tag-color-input"
        aria-label={intl.formatMessage({ id: "color" })}
        value={value || firstColor}
        onChange={(e) => onChange(e.currentTarget.value)}
      />
      {value ? (
        <>
          <span className="badge tag-item" {...tagColorProps(value)}>
            {value}
          </span>
          <Button variant="secondary" size="sm" onClick={() => onChange("")}>
            <FormattedMessage id="actions.clear" />
          </Button>
        </>
      ) : (
        <span className="ml-2 text-muted">
          <FormattedMessage id="none" />
        </span>
      )}
    </div>
  );
};

export const tagObjectTypeMessages: Record<GQL.TagObjectType, string> = {
  [GQL.TagObjectType.Scene]: "scenes",
  [GQL.TagObjectType.SceneMarker]: "markers",
  [GQL.TagObjectType.Audio]: "audios",
  [GQL.TagObjectType.Image]: "images",
  [GQL.TagObjectType.Gallery]: "galleries",
  [GQL.TagObjectType.Group]: "groups",
  [GQL.TagObjectType.Performer]: "performers",
  [GQL.TagObjectType.Studio]: "studios",
  [GQL.TagObjectType.Story]: "stories",
};

/** Chooses what a tag is meant for. None of them means everything. */
export const TagAppliesToInput: React.FC<{
  value: GQL.TagObjectType[];
  onChange: (value: GQL.TagObjectType[]) => void;
}> = ({ value, onChange }) => (
  <div>
    {Object.entries(tagObjectTypeMessages).map(([type, id]) => {
      const t = type as GQL.TagObjectType;
      const checked = value.includes(t);
      return (
        <Form.Check
          inline
          key={type}
          id={`tag-applies-to-${type}`}
          label={<FormattedMessage id={id} />}
          checked={checked}
          onChange={() =>
            onChange(checked ? value.filter((v) => v !== t) : [...value, t])
          }
        />
      );
    })}
    <Form.Text className="text-muted">
      <FormattedMessage
        id={value.length ? "tag_applies_to.some" : "tag_applies_to.everything"}
      />
    </Form.Text>
  </div>
);
