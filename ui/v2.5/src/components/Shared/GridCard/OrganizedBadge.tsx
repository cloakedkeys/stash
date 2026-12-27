import React from "react";
import { faBox } from "@fortawesome/free-solid-svg-icons";
import { OverlayTrigger, Tooltip } from "react-bootstrap";
import { useIntl } from "react-intl";
import { Icon } from "../Icon";

export const OrganizedBadge: React.FC = () => {
  const label = useIntl().formatMessage({ id: "organized" });
  const tooltipId = React.useId();

  return (
    <OverlayTrigger
      overlay={<Tooltip id={tooltipId}>{label}</Tooltip>}
      placement="bottom"
    >
      <span className="organized px-2 py-1" role="img" aria-label={label}>
        <Icon icon={faBox} />
      </span>
    </OverlayTrigger>
  );
};
