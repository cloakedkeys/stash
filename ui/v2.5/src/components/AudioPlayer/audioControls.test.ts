import { readFileSync } from "node:fs";
import { expect, it } from "vitest";

const audio = readFileSync(new URL("./styles.scss", import.meta.url), "utf8");
const player = readFileSync(
  new URL("../ScenePlayer/styles.scss", import.meta.url),
  "utf8"
);

it("uses the floating 10-second controls when the audio bar is too narrow", () => {
  const compact = audio.slice(audio.indexOf("@media (max-width: 380px)"));
  expect(compact).toMatch(
    /\.AudioPlayer \{\s*container: scene-player \/ inline-size;/
  );
  const controls = player.slice(
    player.indexOf("@container scene-player (max-width: 992px)"),
    player.indexOf("@container scene-player (max-width: 768px)")
  );
  expect(controls).toMatch(
    /&\.vjs-has-started \.vjs-big-button-group \{\s*display: flex;/
  );
  expect(controls).toMatch(
    /\.vjs-control-bar \.vjs-skip-backward-10,\s*\.vjs-control-bar \.vjs-skip-forward-10 \{\s*display: none;/
  );
});

it("lets idle playback clear the cover while keeping the bar and keyboard controls reachable", () => {
  const component = readFileSync(
    new URL("./AudioPlayer.tsx", import.meta.url),
    "utf8"
  );
  expect(component).not.toMatch(/inactivityTimeout:\s*0\b/);
  expect(player).toMatch(
    /&\.vjs-has-started\.vjs-user-inactive\.vjs-playing \.vjs-big-button-group \{[^}]*opacity: 0;[^}]*pointer-events: none;/
  );
  expect(audio).toMatch(
    /&\.vjs-user-inactive\.vjs-playing \{\s*\.vjs-control-bar,\s*\.vjs-big-button-group:has\(:focus-visible\) \{[^}]*opacity: 1;[^}]*pointer-events: auto;/
  );
});

it("leaves enough width for the playback rate at the compact breakpoint", () => {
  const compact = audio.slice(audio.indexOf("@media (max-width: 380px)"));
  expect(compact).toMatch(
    /\.vjs-control-bar \.vjs-control\.vjs-playback-rate \{\s*width: 3em;/
  );
  expect(audio).not.toContain(
    ":not(.vjs-progress-control):not(.vjs-time-control)"
  );
});
