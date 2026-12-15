/* XXbiome-ignore @typescript-eslint/naming-convention */

declare module "videojs-abloop" {
  import videojs from "video.js";
  import type Player from "video.js/dist/types/player";
  import type VjsPlugin from "video.js/dist/types/plugin";

  declare function abLoopPlugin(
    window: Window & typeof globalThis,
    player: typeof videojs
  ): abLoopPlugin.Plugin;

  declare namespace abLoopPlugin {
    interface Options {
      start: number | boolean;
      end: number | boolean;
      enabled: boolean;
      loopIfBeforeStart: boolean;
      loopIfAfterEnd: boolean;
      pauseBeforeLooping: boolean;
      pauseAfterLooping: boolean;
    }

    class Plugin extends VjsPlugin {
      getOptions(): Options;
      setOptions(o: Options): void;
      // assignable by callers to be notified whenever the loop options
      // change, whether via setOptions() or any other API method
      onOptionsChange?: (
        details: unknown,
        api: Plugin,
        player: Player
      ) => void;
    }
  }

  export = abLoopPlugin;

  declare module "video.js/dist/types/player" {
    export default interface Player {
      abLoopPlugin: abLoopPlugin.Plugin;
    }
  }
}
