import videojs from "video.js";
import type VideoJsPlayer from "video.js/dist/types/player";
import type Plugin from "video.js/dist/types/plugin";
import type Button from "video.js/dist/types/button";
import type { AbLoopPluginApi } from "./util";

function getAbLoopApi(player: VideoJsPlayer) {
  return player.abLoopPlugin as unknown as AbLoopPluginApi | undefined;
}

interface AbLoopToggleOptions {
  /**
   * Whether to show the button at all (mirrors showAbLoopControls).
   * @default false
   */
  enabled?: boolean;
}

// Icon-only counterpart to the vendor videojs-abloop plugin's own
// "LOOP ON"/"Loop off" text button, shown on mobile only (see styles.scss)
// where that text button is hidden. Uses the normal Button structure
// (icon-placeholder + control-text, same as every built-in button) rather
// than reusing the vendor's own button element, since that element's text
// gets overwritten wholesale (element.textContent = ...) on every change,
// which would wipe out any icon markup injected into it.
class AbLoopToggleButton extends (videojs.getComponent(
  "Button"
) as typeof Button) {
  constructor(player: VideoJsPlayer) {
    super(player);
    this.controlText(this.localize("Toggle AB loop"));

    const refresh = () => {
      const enabled = getAbLoopApi(player)?.getOptions().enabled;
      if (enabled) this.addClass("vjs-ab-loop-active");
      else this.removeClass("vjs-ab-loop-active");
    };
    player.on("abloopchange", refresh);
    refresh();
  }

  buildCSSClass() {
    return `vjs-ab-loop-toggle ${super.buildCSSClass()}`;
  }

  handleClick(event: Event) {
    // Prevent the click from bubbling up and affecting the video player
    event.stopPropagation();

    const player = this.player() as unknown as VideoJsPlayer;
    const api = getAbLoopApi(player);
    if (!api) return;

    const opts = api.getOptions();
    api.setOptions({ ...opts, enabled: !opts.enabled });
  }
}

class AbLoopTogglePlugin extends (videojs.getPlugin(
  "plugin"
) as typeof Plugin) {
  private button: AbLoopToggleButton;
  private added = false;

  constructor(player: VideoJsPlayer, options?: AbLoopToggleOptions) {
    super(player);

    this.button = new AbLoopToggleButton(player);

    player.on("ready", () => {
      if (options?.enabled) this.addButton();
    });
  }

  private addButton() {
    if (this.added) return;
    const { controlBar } = this.player;
    const fullscreenToggle = controlBar.getChild("fullscreenToggle");
    controlBar.addChild(this.button);
    if (fullscreenToggle) {
      controlBar.el().insertBefore(this.button.el(), fullscreenToggle.el());
    }
    this.added = true;
  }
}

// Register the plugin with video.js.
videojs.registerComponent("AbLoopToggleButton", AbLoopToggleButton);
videojs.registerPlugin("abLoopToggle", AbLoopTogglePlugin);

declare module "video.js/dist/types/player" {
  export default interface Player {
    abLoopToggle: () => AbLoopTogglePlugin;
  }
}

export default AbLoopTogglePlugin;
