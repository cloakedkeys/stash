import React from "react";
import { Button, Form } from "react-bootstrap";
import { useIntl } from "react-intl";
import { SortDirectionEnum } from "src/core/generated-graphql";
import { IThenBy, MAX_THEN_BY } from "src/models/list-filter/thenBy";
import { SortByIcon } from "./SortBySelect";

interface IThenBySelectProps {
  sortBy: string | undefined;
  thenBy: IThenBy[];
  options: { value: string; message: string }[];
  onChange: (thenBy: IThenBy[]) => void;
}

/** The second and third sort of a list, in the menu of the first one. */
export const ThenBySelect: React.FC<IThenBySelectProps> = ({
  sortBy,
  thenBy,
  options,
  onChange,
}) => {
  const intl = useIntl();
  const label = intl.formatMessage({ id: "sort_then_by" });

  // nothing is left to sort after a random order
  const used = [sortBy, ...thenBy.map((s) => s.sortBy)];
  if (sortBy === "random") return null;
  const canAdd = thenBy.length < MAX_THEN_BY && !used.includes("random");
  const rows: (IThenBy | undefined)[] = canAdd
    ? [...thenBy, undefined]
    : thenBy;

  function set(index: number, value: IThenBy | undefined) {
    const ret = [...thenBy];
    if (value) ret[index] = value;
    else ret.splice(index, 1);
    // only the last one can be random
    onChange(value?.sortBy === "random" ? ret.slice(0, index + 1) : ret);
  }

  return (
    <div
      className="then-by-select"
      // the menu would use the arrow keys to move to its next item
      onKeyDown={(e) => {
        if (e.key !== "Escape" && e.key !== "Tab") e.stopPropagation();
      }}
    >
      {rows.map((s, i) => (
        <div className="then-by-row" key={i}>
          <span>{label}</span>
          <Form.Control
            as="select"
            size="sm"
            className="btn-secondary"
            aria-label={`${label} ${i + 2}`}
            value={s?.sortBy ?? ""}
            onChange={(e) =>
              set(
                i,
                e.currentTarget.value
                  ? {
                      sortBy: e.currentTarget.value,
                      direction: s?.direction ?? SortDirectionEnum.Asc,
                    }
                  : undefined
              )
            }
          >
            <option value="">–</option>
            {options
              .filter((o) => o.value === s?.sortBy || !used.includes(o.value))
              .map((o) => (
                <option key={o.value} value={o.value}>
                  {o.message}
                </option>
              ))}
          </Form.Control>
          <Button
            variant="secondary"
            size="sm"
            disabled={!s}
            title={intl.formatMessage({
              id:
                s?.direction === SortDirectionEnum.Desc
                  ? "descending"
                  : "ascending",
            })}
            onClick={() =>
              s &&
              set(i, {
                ...s,
                direction:
                  s.direction === SortDirectionEnum.Asc
                    ? SortDirectionEnum.Desc
                    : SortDirectionEnum.Asc,
              })
            }
          >
            <SortByIcon sortDirection={s?.direction ?? SortDirectionEnum.Asc} />
          </Button>
        </div>
      ))}
    </div>
  );
};
