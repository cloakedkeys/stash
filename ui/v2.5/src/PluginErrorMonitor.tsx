import React from "react";
import { useIntl } from "react-intl";
import { usePluginErrorSubscribe } from "./core/StashService";
import { useCanAdminister } from "./hooks/CurrentUser";
import { useToast } from "./hooks/Toast";

/** Shows administrators the errors of plugins that run on the server. */
export const PluginErrorMonitor: React.FC = () => {
  const intl = useIntl();
  const Toast = useToast();
  const canAdminister = useCanAdminister();

  usePluginErrorSubscribe(!canAdminister, ({ plugin_name, message, count }) =>
    Toast.error(
      intl.formatMessage(
        { id: "errors.plugin" },
        { plugin: plugin_name, message, count }
      )
    )
  );

  return null;
};
