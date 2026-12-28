import React from "react";
import { Badge } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import cx from "classnames";

export const HiddenTagBadge: React.FC<{ className?: string }> = ({
  className,
}) => {
  const intl = useIntl();

  return (
    <Badge
      variant="secondary"
      className={cx("tag-hidden-badge", className)}
      title={intl.formatMessage({ id: "hide_from_pickers" })}
    >
      <FormattedMessage id="hidden" />
    </Badge>
  );
};
