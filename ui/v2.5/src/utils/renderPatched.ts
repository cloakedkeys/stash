import type React from "react";

/**
 * For tests that look at what a component returns, without rendering it. A
 * component from PatchComponent returns another one, which does the work.
 */
export function renderPatched(
  component: unknown,
  props: object
): React.ReactElement {
  const { type, props: inner } = (component as (p: object) => unknown)(
    props
  ) as React.ReactElement;
  return (type as (p: object) => React.ReactElement)(inner);
}
