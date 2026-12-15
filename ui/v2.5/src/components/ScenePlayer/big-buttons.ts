import videojs from "video.js";
import type VideoJsPlayer from "video.js/dist/types/player";
import type Component from "video.js/dist/types/component";
import type Plugin from "video.js/dist/types/plugin";
import type BigPlayButtonType from "video.js/dist/types/big-play-button";
import type Button from "video.js/dist/types/button";
import type { AbLoopOptions, AbLoopPluginApi } from "./util";

// prettier-ignore
const BigPlayButton = videojs.getComponent(
  "BigPlayButton"
) as typeof BigPlayButtonType;

class BigPlayPauseButton extends BigPlayButton {
  handleClick(event: KeyboardEvent | MouseEvent | TouchEvent) {
    if (this.player().paused()) {
      super.handleClick(event);
    } else {
      this.player().pause();
    }
  }

  buildCSSClass() {
    return "vjs-control vjs-button vjs-big-play-pause-button";
  }
}

function getAbLoopApi(player: VideoJsPlayer) {
  return player.abLoopPlugin as unknown as AbLoopPluginApi | undefined;
}

type AbBoundButtonOptions = ConstructorParameters<typeof Button>[1] & {
  bound: "start" | "end";
};

// Sets the AB-loop start/end point to the current playback position. Lives
// in the floating button group (mobile only, see styles.scss) as the
// touch-friendly counterpart to the Start/End buttons the videojs-abloop
// plugin itself renders in the control bar on desktop.
class AbBoundButton extends (videojs.getComponent("Button") as typeof Button) {
  private bound: "start" | "end";

  constructor(player: VideoJsPlayer, options: AbBoundButtonOptions) {
    super(player, options);
    this.bound = options.bound;
    this.controlText(
      this.localize(
        this.bound === "start" ? "Set AB loop start" : "Set AB loop end"
      )
    );

    // recolor once this bound has actually been set (as opposed to still
    // sitting at the vendor plugin's start:0/end:false defaults), so
    // there's some feedback beyond remembering whether it was tapped -
    // see styles.scss's vjs-ab-bound-active
    const refresh = () => {
      const opts = getAbLoopApi(player)?.getOptions();
      const isSet =
        this.bound === "start"
          ? typeof opts?.start === "number" && opts.start > 0
          : typeof opts?.end === "number";
      this.toggleClass("vjs-ab-bound-active", isSet);
    };
    player.on("abloopchange", refresh);
    refresh();
  }

  buildCSSClass() {
    // called synchronously from within super(), before the constructor body
    // below runs - so this.bound isn't set yet at this point. this.options_
    // is though (Component's own constructor populates it before calling
    // createEl(), which is what triggers this).
    const bound = (this.options_ as AbBoundButtonOptions).bound;
    return `vjs-ab-${bound}-button ${super.buildCSSClass()}`;
  }

  handleClick(event: Event) {
    // Prevent the click from bubbling up and affecting the video player
    event.stopPropagation();

    const player = this.player() as unknown as VideoJsPlayer;
    const api = getAbLoopApi(player);
    if (!api) return;

    const opts = api.getOptions();
    const changes: Partial<AbLoopOptions> =
      this.bound === "start"
        ? { start: player.currentTime() }
        : { end: player.currentTime() };
    api.setOptions({ ...opts, ...changes });
  }
}

type ComponentOptions = ConstructorParameters<typeof Component>[1];
type BigButtonGroupOptions = ComponentOptions & { showAbLoop?: boolean };

class BigButtonGroup extends videojs.getComponent("Component") {
  constructor(player: VideoJsPlayer, options?: BigButtonGroupOptions) {
    super(player, options);

    if (options?.showAbLoop) {
      this.addChild("AbBoundButton", { bound: "start" });
    }

    // The skip buttons read their seconds from playerOptions, which only
    // children declared through `children` receive automatically.
    const skipOptions = { playerOptions: player.options_ };
    this.addChild("SkipBackward", skipOptions);
    this.addChild("BigPlayPauseButton");
    this.addChild("SkipForward", skipOptions);

    if (options?.showAbLoop) {
      this.addChild("AbBoundButton", { bound: "end" });
    }
  }

  createEl() {
    return super.createEl("div", {
      className: "vjs-big-button-group",
    });
  }
}

interface BigButtonsOptions {
  showAbLoop?: boolean;
}

class BigButtonsPlugin extends (videojs.getPlugin("plugin") as typeof Plugin) {
  constructor(player: VideoJsPlayer, options?: BigButtonsOptions) {
    super(player);

    player.ready(() => {
      player.addChild("BigButtonGroup", {
        showAbLoop: options?.showAbLoop ?? false,
      });
    });
  }
}

// Register the plugin with video.js.
videojs.registerComponent("BigButtonGroup", BigButtonGroup);
videojs.registerComponent("BigPlayPauseButton", BigPlayPauseButton);
videojs.registerComponent("AbBoundButton", AbBoundButton);
videojs.registerPlugin("bigButtons", BigButtonsPlugin);

declare module "video.js/dist/types/player" {
  export default interface Player {
    bigButtons: () => BigButtonsPlugin;
  }
}

export default BigButtonsPlugin;
