import React, { useMemo, useRef, useState } from "react";
import {
  components as reactSelectComponents,
  IndicatorsContainerProps,
  OnChangeValue,
  StylesConfig,
  GroupBase,
  OptionsOrGroups,
  Options,
  InputActionMeta,
  InputProps,
  SelectInstance,
} from "react-select";
import AsyncSelect from "react-select/async";
import AsyncCreatableSelect, {
  AsyncCreatableProps,
} from "react-select/async-creatable";
import cx from "classnames";
import { Button } from "react-bootstrap";
import { FormattedMessage } from "react-intl";

import { useToast } from "src/hooks/Toast";
import { useDebounce } from "src/hooks/debounce";
import { IHasID } from "src/utils/data";
import { LockFieldButton, useFieldLocked } from "./LockFieldButton";

export type Option<T> = { value: string; object: T };

interface ISelectProps<T, IsMulti extends boolean>
  extends AsyncCreatableProps<Option<T>, IsMulti, GroupBase<Option<T>>> {
  selectedOptions?: OnChangeValue<Option<T>, IsMulti>;
  creatable?: boolean;
  isLoading?: boolean;
  isDisabled?: boolean;
  placeholder?: string;
  showDropdown?: boolean;
  groupHeader?: string;
  noOptionsMessageText?: string | null;
  selectRef?: React.Ref<SelectInstance<Option<T>, IsMulti>>;
  onPaste?: React.ClipboardEventHandler<HTMLInputElement>;
}

interface IFilterSelectProps<T, IsMulti extends boolean>
  extends Pick<
    ISelectProps<T, IsMulti>,
    | "selectedOptions"
    | "isLoading"
    | "isMulti"
    | "components"
    | "placeholder"
    | "closeMenuOnSelect"
  > {}

const getSelectedItems = <T,>(
  selectedItems: OnChangeValue<Option<T>, boolean>
) => {
  if (Array.isArray(selectedItems)) {
    return selectedItems;
  } else if (selectedItems) {
    return [selectedItems];
  } else {
    return [];
  }
};

// renders the lock toggle of a lockable field before the clear and dropdown
// indicators. Disabling the select hides those, leaving only the lock.
const LockIndicatorsContainer = <T, IsMulti extends boolean>(
  props: IndicatorsContainerProps<Option<T>, IsMulti, GroupBase<Option<T>>>
) => (
  <reactSelectComponents.IndicatorsContainer {...props}>
    <LockFieldButton />
    {props.children}
  </reactSelectComponents.IndicatorsContainer>
);

// has to stay the same component, or typing would lose the focus. So the
// handler comes from the properties of the select.
const PasteInput = <T, IsMulti extends boolean>(
  props: InputProps<Option<T>, IsMulti, GroupBase<Option<T>>>
) => {
  const { onPaste } = props.selectProps as unknown as ISelectProps<T, IsMulti>;
  return <reactSelectComponents.Input {...props} onPaste={onPaste} />;
};

export type OptionList<T> = OptionsOrGroups<Option<T>, GroupBase<Option<T>>>;

function flattenOptions<T>(options: OptionList<T>): Option<T>[] {
  return options.flatMap((o) => ("options" in o ? o.options : o));
}

const SelectComponent = <T, IsMulti extends boolean>(
  props: ISelectProps<T, IsMulti>
) => {
  const locked = useFieldLocked();
  const {
    selectedOptions,
    isDisabled: disabledProp = false,
    creatable = false,
    components,
    placeholder,
    showDropdown = true,
    noOptionsMessageText: noOptionsMessage = "None",
    selectRef,
  } = props;
  const isDisabled = disabledProp || locked;

  const styles: StylesConfig<Option<T>, IsMulti> = {
    option: (base) => ({
      ...base,
      color: "#000",
    }),
    container: (base, state) => ({
      ...base,
      zIndex: state.isFocused ? 10 : base.zIndex,
    }),
    multiValueRemove: (base, state) => ({
      ...base,
      color: state.isFocused ? base.color : "#333333",
    }),
  };

  const componentProps = {
    ...props,
    isDisabled,
    styles,
    defaultOptions: true,
    isClearable: true,
    value: selectedOptions ?? null,
    className: cx("react-select", props.className),
    classNamePrefix: "react-select",
    noOptionsMessage: () => noOptionsMessage,
    placeholder: isDisabled ? "" : placeholder,
    components: {
      IndicatorsContainer: LockIndicatorsContainer,
      ...(props.onPaste && { Input: PasteInput }),
      ...components,
      IndicatorSeparator: () => null,
      ...((!showDropdown || isDisabled) && { DropdownIndicator: () => null }),
      ...(isDisabled && { MultiValueRemove: () => null }),
    },
  };

  return creatable ? (
    <AsyncCreatableSelect {...componentProps} ref={selectRef} />
  ) : (
    <AsyncSelect {...componentProps} ref={selectRef} />
  );
};

export interface IFilterValueProps<T> {
  values?: T[];
  onSelect?: (item: T[]) => void;
}

export interface IFilterProps {
  noSelectionString?: string;
  className?: string;
  active?: boolean;
  isMulti?: boolean;
  isClearable?: boolean;
  isDisabled?: boolean;
  creatable?: boolean;
  menuPortalTarget?: HTMLElement | null;
  onPaste?: React.ClipboardEventHandler<HTMLInputElement>;
}

export interface IFilterComponentProps<T> extends IFilterProps {
  loadOptions: (inputValue: string) => Promise<OptionList<T>>;
  onCreate?: (name: string) => Promise<{
    value: string;
    item: T;
    message: string;
    /** Deletes the new item again. The message has an Undo button if it's set */
    undo?: () => Promise<void>;
  }>;
  getNamedObject?: (id: string, name: string) => T;
  isValidNewOption?: (
    inputValue: string,
    options: T[],
    selected: T[]
  ) => boolean;
}

export const FilterSelectComponent = <
  T extends IHasID,
  IsMulti extends boolean,
>(
  props: IFilterValueProps<T> &
    IFilterComponentProps<T> &
    IFilterSelectProps<T, IsMulti>
) => {
  const {
    values,
    isMulti,
    onSelect,
    creatable = false,
    isValidNewOption,
    getNamedObject,
    loadOptions,
  } = props;
  const [loading, setLoading] = useState(false);
  const Toast = useToast();

  const selectRef = useRef<SelectInstance<Option<T>, IsMulti>>(null);
  const [inputValue, setInputValue] = useState("");
  // what the list was last filled with
  const loadedOptions = useRef<Option<T>[]>([]);
  // for the Undo button, which is pressed later
  const latest = useRef({ values, onSelect });
  latest.current = { values, onSelect };

  // Keep the typed text after choosing an option, so that more can be chosen
  // from the same list.
  const closeMenuOnSelect = props.closeMenuOnSelect ?? !isMulti;
  const keepInput = isMulti && !closeMenuOnSelect;

  function onInputChange(value: string, { action }: InputActionMeta) {
    const newValue = keepInput && action === "set-value" ? inputValue : value;
    setInputValue(newValue);
    return newValue;
  }

  function clearInput() {
    selectRef.current?.onInputChange("", {
      action: "input-change",
      prevInputValue: inputValue,
    });
  }

  const selectedOptions = useMemo(() => {
    if (isMulti && values) {
      return values.map(
        (value) =>
          ({
            object: value,
            value: value.id,
          }) as Option<T>
      ) as unknown as OnChangeValue<Option<T>, IsMulti>;
    }

    if (values?.length) {
      return {
        object: values[0],
        value: values[0].id,
      } as OnChangeValue<Option<T>, IsMulti>;
    }
  }, [values, isMulti]);

  const onChange = (selectedItems: OnChangeValue<Option<T>, boolean>) => {
    const selected = getSelectedItems(selectedItems);

    onSelect?.(selected.map((item) => item.object));

    if (!keepInput || !inputValue) return;

    const hasMore = loadedOptions.current.some(
      (o) => !selected.some((s) => s.value === o.value)
    );
    if (hasMore) {
      // typing something else replaces the text
      requestAnimationFrame(() => selectRef.current?.inputRef?.select());
    } else {
      clearInput();
    }
  };

  function undoButton(item: T, undo: () => Promise<void>) {
    let pressed = false;
    async function onUndo() {
      if (pressed) return;
      pressed = true;
      try {
        await undo();
        const { values: current, onSelect: select } = latest.current;
        select?.((current ?? []).filter((v) => v.id !== item.id));
        Toast.success(<FormattedMessage id="toast.undone" />);
      } catch (e) {
        Toast.error(e);
      }
    }

    return (
      <Button variant="link" size="sm" className="toast-undo" onClick={onUndo}>
        <FormattedMessage id="actions.undo" />
      </Button>
    );
  }

  const onCreate =
    creatable && props.onCreate
      ? async (name: string) => {
          try {
            setLoading(true);
            const {
              value,
              item: newItem,
              message,
              undo,
            } = await props.onCreate!(name);
            clearInput();
            const newItemOption = {
              object: newItem,
              value,
            } as Option<T>;
            if (!isMulti) {
              onChange(newItemOption);
            } else {
              const o = (selectedOptions ?? []) as Option<T>[];
              onChange([...o, newItemOption]);
            }

            Toast.toast({
              content: (
                <span>
                  {message}: <b>{name}</b>
                  {undo && undoButton(newItem, undo)}
                </span>
              ),
              delay: undo ? 5000 : undefined,
            });
          } catch (e) {
            Toast.error(e);
          } finally {
            setLoading(false);
          }
        }
      : undefined;

  const getNewOptionData =
    creatable && getNamedObject
      ? (_inputValue: string, optionLabel: React.ReactNode) => {
          return {
            value: "",
            object: getNamedObject("", optionLabel as string),
          };
        }
      : undefined;

  const validNewOption =
    creatable && isValidNewOption
      ? (input: string, value: Options<Option<T>>, options: OptionList<T>) => {
          return isValidNewOption(
            input,
            flattenOptions(options).map((o) => o.object),
            value.map((o) => o.object)
          );
        }
      : undefined;

  const debounceDelay = 100;
  const lastRequest = useRef(0);
  const debounceLoadOptions = useDebounce((input, callback) => {
    const request = ++lastRequest.current;
    loadOptions(input).then((options) => {
      // an answer to an older text can come later, and isn't shown
      if (request === lastRequest.current) {
        loadedOptions.current = flattenOptions(options);
      }
      callback(options);
    });
  }, debounceDelay);

  return (
    <SelectComponent<T, IsMulti>
      {...props}
      loadOptions={debounceLoadOptions}
      isLoading={props.isLoading || loading}
      onChange={onChange}
      selectedOptions={selectedOptions}
      onCreateOption={onCreate}
      getNewOptionData={getNewOptionData}
      isValidNewOption={validNewOption}
      selectRef={selectRef}
      inputValue={inputValue}
      onInputChange={onInputChange}
      closeMenuOnSelect={closeMenuOnSelect}
      // touch screens would leave the field, which clears the text
      blurInputOnSelect={keepInput ? false : undefined}
    />
  );
};

export interface IFilterIDProps<T> {
  ids?: string[];
  onSelect?: (item: T[]) => void;
}

export function toOption<T extends IHasID>(item: T): Option<T> {
  return {
    value: item.id,
    object: item,
  };
}
