import React, { useEffect, useState } from "react";
import { Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import { normalizeImageKind } from "./imageKind";

// A small box under a picture for what kind of picture it is, such as face.
// It saves when it loses focus or on Enter, if the kind changed.
export const ImageKindInput: React.FC<{
  kind: string | null | undefined;
  // the id of a datalist with the suggestions
  listId: string;
  label: string;
  disabled?: boolean;
  onSave: (kind: string | null) => void;
}> = ({ kind, listId, label, disabled, onSave }) => {
  const intl = useIntl();
  const [value, setValue] = useState(kind ?? "");
  useEffect(() => setValue(kind ?? ""), [kind]);
  const normalized = normalizeImageKind(value);

  function save() {
    if (normalized === undefined || normalized === (kind ?? "")) return;
    setValue(normalized);
    onSave(normalized || null);
  }

  return (
    <Form.Control
      size="sm"
      className="image-kind-input"
      list={listId}
      value={value}
      disabled={disabled}
      maxLength={64}
      aria-label={label}
      placeholder={intl.formatMessage({ id: "image_kind.placeholder" })}
      isInvalid={normalized === undefined}
      title={
        normalized === undefined
          ? intl.formatMessage({ id: "image_kind.invalid" })
          : undefined
      }
      onChange={(event) => setValue(event.currentTarget.value)}
      onBlur={save}
      onKeyDown={(event: React.KeyboardEvent<HTMLInputElement>) => {
        if (event.key === "Enter") {
          event.preventDefault();
          save();
        }
      }}
    />
  );
};

export const ImageKindSuggestions: React.FC<{
  id: string;
  kinds: string[];
}> = ({ id, kinds }) => (
  <datalist id={id}>
    {kinds.map((kind) => (
      <option key={kind} value={kind} />
    ))}
  </datalist>
);
