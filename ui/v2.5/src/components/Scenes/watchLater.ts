import { useCallback } from "react";
import { useIntl } from "react-intl";
import { mutateSceneSetWatchLater } from "src/core/StashService";
import { useToast } from "src/hooks/Toast";

/** Adds scenes to the user's watch later list, or removes them. */
export function useSetWatchLater() {
  const intl = useIntl();
  const Toast = useToast();

  return useCallback(
    async (ids: string[], value: boolean) => {
      try {
        await mutateSceneSetWatchLater(ids, value);
        Toast.success(
          intl.formatMessage(
            { id: value ? "toast.watch_later" : "toast.not_watch_later" },
            { count: ids.length }
          )
        );
      } catch (e) {
        Toast.error(e);
      }
    },
    [intl, Toast]
  );
}
