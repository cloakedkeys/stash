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
