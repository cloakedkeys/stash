import React, { PropsWithChildren, useEffect, useMemo } from "react";
import { Button, ButtonGroup, Dropdown } from "react-bootstrap";
import Mousetrap from "mousetrap";
import { FormattedMessage, useIntl } from "react-intl";
import { IconDefinition } from "@fortawesome/fontawesome-svg-core";
import { Icon } from "../Shared/Icon";
import {
  faEllipsisH,
  faPencil,
  faPencilAlt,
  faPlay,
  faTrash,
} from "@fortawesome/free-solid-svg-icons";
import cx from "classnames";
import * as GQL from "src/core/generated-graphql";
import { useCanAdminister, useCanModify } from "src/hooks/CurrentUser";
import { createPortal } from "react-dom";

export const OperationDropdown: React.FC<
  PropsWithChildren<{
    className?: string;
    menuPortalTarget?: HTMLElement;
    menuClassName?: string;
    icon?: IconDefinition;
    id?: string;
    title?: string;
    toggleClassName?: string;
    size?: "sm" | "lg";
    onClick?: (e: React.MouseEvent) => void;
  }>
> = ({
  className,
  menuPortalTarget,
  menuClassName,
  icon = faEllipsisH,
  id = "more-menu",
  title,
  toggleClassName,
  size,
  onClick,
  children,
}) => {
  if (!children) return null;

  const menu = (
    <Dropdown.Menu className={cx("bg-secondary text-white", menuClassName)}>
      {children}
    </Dropdown.Menu>
  );

  return (
    <Dropdown className={className} as={ButtonGroup} onClick={onClick}>
      <Dropdown.Toggle
        variant="secondary"
        id={id}
        className={toggleClassName}
        size={size}
        title={title}
      >
        <Icon icon={icon} />
      </Dropdown.Toggle>
      {menuPortalTarget ? createPortal(menu, menuPortalTarget) : menu}
    </Dropdown>
  );
};

export const OperationDropdownItem: React.FC<{
  text: string;
  onClick: () => void;
  className?: string;
  disabledReason?: string;
}> = ({ text, onClick, className, disabledReason }) => {
  return (
    <Dropdown.Item
      className={cx("bg-secondary text-white", className, {
        "disabled-with-reason": disabledReason,
      })}
      aria-disabled={!!disabledReason}
      title={disabledReason}
      onClick={onClick}
    >
      {text}
    </Dropdown.Item>
  );
};

// An operation drawn as an icon button. Like OperationDropdownItem, it is greyed
// out with the reason as its tooltip when it can't be used, and still clickable
// so that onClick can tell the reason. The text stays its name.
const OperationIconButton: React.FC<{ operation: IListFilterOperation }> = ({
  operation,
}) => {
  const { disabledReason } = operation;
  return (
    <Button
      variant={operation.buttonVariant ?? "secondary"}
      onClick={operation.onClick}
      aria-label={operation.text}
      aria-disabled={!!disabledReason}
      title={disabledReason ?? operation.text}
      className={cx(operation.className, {
        "disabled-with-reason": disabledReason,
      })}
    >
      <Icon icon={operation.icon!} />
    </Button>
  );
};

export interface IListFilterOperation {
  text: string;
  onClick: () => void;
  isDisplayed?: () => boolean;
  // only shown to accounts with this role
  requiredRole?: GQL.RoleEnum;
  icon?: IconDefinition;
  buttonVariant?: string;
  className?: string;
  // greyed out, with this as the tooltip. onClick should tell it as well
  disabledReason?: string;
}

function useAllowedOperations(operations?: IListFilterOperation[]) {
  const canModify = useCanModify();
  const canAdminister = useCanAdminister();

  return operations?.filter((o) => {
    switch (o.requiredRole) {
      case GQL.RoleEnum.Admin:
        return canAdminister;
      case GQL.RoleEnum.Modify:
        return canModify;
      default:
        return true;
    }
  });
}

interface IListOperationButtonsProps {
  onSelectAll?: () => void;
  onSelectNone?: () => void;
  onInvertSelection?: () => void;
  onEdit?: () => void;
  onDelete?: () => void;
  itemsSelected?: boolean;
  otherOperations?: IListFilterOperation[];
}

export const ListOperationButtons: React.FC<IListOperationButtonsProps> = ({
  onSelectAll,
  onSelectNone,
  onInvertSelection,
  onEdit: onEditProp,
  onDelete: onDeleteProp,
  itemsSelected,
  otherOperations: otherOperationsProp,
}) => {
  const intl = useIntl();
  const canModify = useCanModify();
  const onEdit = canModify ? onEditProp : undefined;
  const onDelete = canModify ? onDeleteProp : undefined;
  const otherOperations = useAllowedOperations(otherOperationsProp);

  useEffect(() => {
    Mousetrap.bind("s a", () => onSelectAll?.());
    Mousetrap.bind("s n", () => onSelectNone?.());
    Mousetrap.bind("s i", () => onInvertSelection?.());

    return () => {
      Mousetrap.unbind("s a");
      Mousetrap.unbind("s n");
      Mousetrap.unbind("s i");
    };
  }, [onSelectAll, onSelectNone, onInvertSelection]);

  const buttons = useMemo(() => {
    const ret = (otherOperations ?? []).filter((o) => {
      if (!o.icon) {
        return false;
      }

      if (!o.isDisplayed) {
        return true;
      }

      return o.isDisplayed();
    });

    if (itemsSelected) {
      if (onEdit) {
        ret.push({
          icon: faPencilAlt,
          text: intl.formatMessage({ id: "actions.edit" }),
          onClick: onEdit,
        });
      }
      if (onDelete) {
        ret.push({
          icon: faTrash,
          text: intl.formatMessage({ id: "actions.delete" }),
          onClick: onDelete,
          buttonVariant: "danger",
        });
      }
    }

    return ret;
  }, [otherOperations, itemsSelected, onEdit, onDelete, intl]);

  const operationButtons = useMemo(() => {
    return (
      <>
        {buttons.map((button) => (
          <OperationIconButton key={button.text} operation={button} />
        ))}
      </>
    );
  }, [buttons]);

  const moreDropdown = useMemo(() => {
    function renderSelectAll() {
      if (onSelectAll) {
        return (
          <Dropdown.Item
            key="select-all"
            className="bg-secondary text-white"
            onClick={() => onSelectAll?.()}
          >
            <FormattedMessage id="actions.select_all" />
          </Dropdown.Item>
        );
      }
    }

    function renderSelectNone() {
      if (onSelectNone) {
        return (
          <Dropdown.Item
            key="select-none"
            className="bg-secondary text-white"
            onClick={() => onSelectNone?.()}
          >
            <FormattedMessage id="actions.select_none" />
          </Dropdown.Item>
        );
      }
    }

    function renderInvertSelection() {
      if (onInvertSelection) {
        return (
          <Dropdown.Item
            key="invert-selection"
            className="bg-secondary text-white"
            onClick={() => onInvertSelection?.()}
          >
            <FormattedMessage id="actions.invert_selection" />
          </Dropdown.Item>
        );
      }
    }

    const options = [
      renderSelectAll(),
      renderSelectNone(),
      renderInvertSelection(),
    ].filter((o) => o);

    if (otherOperations) {
      otherOperations
        .filter((o) => {
          // buttons with icons are rendered in the button group
          if (o.icon) {
            return false;
          }

          if (!o.isDisplayed) {
            return true;
          }

          return o.isDisplayed();
        })
        .forEach((o) => {
          options.push(
            <OperationDropdownItem
              key={o.text}
              onClick={o.onClick}
              text={o.text}
              className={o.className}
              disabledReason={o.disabledReason}
            />
          );
        });
    }

    return (
      <OperationDropdown>
        {options.length > 0 ? options : undefined}
      </OperationDropdown>
    );
  }, [otherOperations, onSelectAll, onSelectNone, onInvertSelection]);

  // don't render anything if there are no buttons or operations
  if (buttons.length === 0 && !moreDropdown) {
    return null;
  }

  return (
    <ButtonGroup>
      {operationButtons}
      {moreDropdown}
    </ButtonGroup>
  );
};

export const ListOperations: React.FC<{
  items: number;
  hasSelection?: boolean;
  operations?: IListFilterOperation[];
  onEdit?: () => void;
  onDelete?: () => void;
  onPlay?: () => void;
  editDisabledReason?: string;
  deleteDisabledReason?: string;
  operationsClassName?: string;
  operationsMenuClassName?: string;
}> = ({
  items,
  hasSelection = false,
  operations: operationsProp = [],
  onEdit: onEditProp,
  onDelete: onDeleteProp,
  onPlay,
  editDisabledReason,
  deleteDisabledReason,
  operationsClassName = "list-operations",
  operationsMenuClassName,
}) => {
  const intl = useIntl();
  const canModify = useCanModify();
  const onEdit = canModify ? onEditProp : undefined;
  const onDelete = canModify ? onDeleteProp : undefined;
  const operations = useAllowedOperations(operationsProp) ?? [];

  const dropdownOperations = useMemo(() => {
    return operations.filter((o) => {
      if (o.icon) {
        return false;
      }

      if (!o.isDisplayed) {
        return true;
      }

      return o.isDisplayed();
    });
  }, [operations]);

  const buttons = useMemo(() => {
    const otherButtons = (operations ?? []).filter((o) => {
      if (!o.icon) {
        return false;
      }

      if (!o.isDisplayed) {
        return true;
      }

      return o.isDisplayed();
    });

    const ret: React.ReactNode[] = [];

    function addButton(b: React.ReactNode | null) {
      if (b) {
        ret.push(b);
      }
    }

    const playButton =
      items && onPlay ? (
        <Button
          className="play-button"
          variant="secondary"
          onClick={() => onPlay()}
          title={intl.formatMessage({ id: "actions.play" })}
        >
          <Icon icon={faPlay} />
        </Button>
      ) : null;

    const editButton =
      hasSelection && onEdit ? (
        <Button
          className={cx("edit-existing-button", {
            "disabled-with-reason": editDisabledReason,
          })}
          variant="secondary"
          aria-disabled={!!editDisabledReason}
          title={editDisabledReason}
          onClick={() => onEdit()}
        >
          <Icon icon={faPencil} />
        </Button>
      ) : null;

    const deleteButton =
      hasSelection && onDelete ? (
        <Button
          variant="danger"
          className={cx("delete-button btn-danger-minimal", {
            "disabled-with-reason": deleteDisabledReason,
          })}
          aria-disabled={!!deleteDisabledReason}
          title={deleteDisabledReason}
          onClick={() => onDelete()}
        >
          <Icon icon={faTrash} />
        </Button>
      ) : null;

    addButton(playButton);
    addButton(editButton);
    addButton(deleteButton);

    otherButtons.forEach((button) => {
      addButton(<OperationIconButton key={button.text} operation={button} />);
    });

    if (ret.length === 0) {
      return null;
    }

    return ret;
  }, [
    operations,
    hasSelection,
    onDelete,
    onEdit,
    onPlay,
    items,
    intl,
    editDisabledReason,
    deleteDisabledReason,
  ]);

  if (dropdownOperations.length === 0 && !buttons) {
    return null;
  }

  return (
    <div className="list-operations">
      <ButtonGroup>
        {buttons}

        {dropdownOperations.length > 0 && (
          <OperationDropdown
            className={operationsClassName}
            menuClassName={operationsMenuClassName}
            menuPortalTarget={document.body}
          >
            {dropdownOperations.map((o) => (
              <OperationDropdownItem
                key={o.text}
                onClick={o.onClick}
                text={o.text}
                className={o.className}
                disabledReason={o.disabledReason}
              />
            ))}
          </OperationDropdown>
        )}
      </ButtonGroup>
    </div>
  );
};
