import React, { useRef, useState } from "react";
import { FormattedMessage, useIntl } from "react-intl";
import { faTags } from "@fortawesome/free-solid-svg-icons";
import {
  queryFindTagsByName,
  queryTagUsableFor,
  useTagCreate,
} from "src/core/StashService";
import * as GQL from "src/core/generated-graphql";
import { ModalComponent } from "src/components/Shared/Modal";
import { useToast } from "src/hooks/Toast";
import { namesToCreate, splitPastedTags } from "./tagPaste";
import type { Tag } from "./TagSelect";

interface IOptions {
  values?: Tag[];
  onSelect?: (tags: Tag[]) => void;
  excludeIds: string[];
  creatable: boolean;
  // the name of the tag being edited, which can't be created here
  reservedName?: string;
  /** what the tags are chosen for. Hidden tags, or ones meant for something else, aren't added. */
  forType?: GQL.TagObjectType;
}

async function findTag(name: string) {
  const { data } = await queryFindTagsByName(name);
  const lower = name.toLowerCase();
  const { tags } = data.findTags;
  return (
    tags.find((t) => t.name.toLowerCase() === lower) ??
    tags.find((t) => t.aliases.some((a) => a.toLowerCase() === lower))
  );
}

/** Adds a pasted list of tags to a field. Asks before creating new ones. */
export function useTagPaste(options: IOptions) {
  const intl = useIntl();
  const Toast = useToast();
  const [createTag] = useTagCreate();
  const [newNames, setNewNames] = useState<string[]>([]);
  const [creating, setCreating] = useState(false);

  // the field can change while the tags are looked up
  const latest = useRef(options);
  latest.current = options;

  // leaves out the tags that can't be chosen here, and says which
  async function usable(tags: Tag[]) {
    const { forType } = latest.current;
    if (!forType) return tags;
    const ok = await Promise.all(
      tags.map((t) => queryTagUsableFor(t.name, forType))
    );
    const hidden = tags.filter((_, i) => !ok[i]);
    if (hidden.length) {
      Toast.toast({
        variant: "warning",
        content: intl.formatMessage(
          { id: "toast.tags_hidden_here" },
          { count: hidden.length, names: hidden.map((t) => t.name).join(", ") }
        ),
        delay: 5000,
      });
    }
    return tags.filter((_, i) => ok[i]);
  }

  function add(tags: Tag[]) {
    const { values = [], onSelect, excludeIds } = latest.current;
    const skip = new Set([...values.map((v) => v.id), ...excludeIds]);
    const added = tags.filter((t) => {
      if (skip.has(t.id)) return false;
      skip.add(t.id);
      return true;
    });
    if (added.length) onSelect?.([...values, ...added]);
  }

  async function addNames(text: string, names: string[]) {
    try {
      // the name of a tag can have a comma
      const whole = await findTag(text.trim());
      if (whole) {
        add(await usable([whole]));
        return;
      }

      const found = await Promise.all(names.map(findTag));
      add(await usable(found.flatMap((t) => t ?? [])));

      const missing = names.filter((_, i) => !found[i]);
      if (!missing.length) return;

      const { creatable, reservedName } = latest.current;
      const { create, skipped } = namesToCreate(missing, reservedName);
      if (skipped.length) {
        Toast.toast({
          variant: "warning",
          content: intl.formatMessage(
            { id: "toast.tag_is_being_edited" },
            { name: skipped[0] }
          ),
          delay: 5000,
        });
      }
      if (!create.length) return;

      if (creatable) {
        setNewNames(create);
      } else {
        Toast.toast({
          variant: "warning",
          content: intl.formatMessage(
            { id: "toast.tags_not_found" },
            { names: create.join(", ") }
          ),
          delay: 5000,
        });
      }
    } catch (e) {
      Toast.error(e);
    }
  }

  async function createAll() {
    setCreating(true);
    const created: Tag[] = [];
    try {
      for (const name of newNames) {
        const result = await createTag({ variables: { input: { name } } });
        if (result.data?.tagCreate) created.push(result.data.tagCreate);
      }
      Toast.success(
        intl.formatMessage(
          { id: "toast.tags_created" },
          { count: created.length }
        )
      );
    } catch (e) {
      Toast.error(e);
    } finally {
      add(created);
      setNewNames([]);
      setCreating(false);
    }
  }

  function onPaste(e: React.ClipboardEvent) {
    const text = e.clipboardData.getData("text");
    const names = splitPastedTags(text);
    if (!names) return;

    e.preventDefault();
    addNames(text, names);
  }

  const dialog = newNames.length > 0 && (
    <ModalComponent
      show
      icon={faTags}
      header={intl.formatMessage(
        { id: "dialogs.create_tags.heading" },
        { count: newNames.length }
      )}
      accept={{
        text: intl.formatMessage({ id: "actions.create" }),
        onClick: createAll,
      }}
      cancel={{ onClick: () => setNewNames([]) }}
      isRunning={creating}
    >
      <p>
        <FormattedMessage id="dialogs.create_tags.description" />
      </p>
      <ul className="create-tags-list">
        {newNames.map((name) => (
          <li key={name}>{name}</li>
        ))}
      </ul>
    </ModalComponent>
  );

  return { onPaste, dialog };
}
