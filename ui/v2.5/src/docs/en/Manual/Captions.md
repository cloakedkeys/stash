# Captions

Stash supports captioning with SRT, VTT, ASS and SSA files. Only the text and italics, bold and underlined text of ASS and SSA files are shown, without their fonts, colours, positions and drawings.

Captions will only be detected if they are located in the same folder as the corresponding scene file.

Ensure the caption files follow these naming conventions:

## Scene

- {scene_file_name}.{language_code}.{ext}
- {scene_file_name}.{ext}

Where `{language_code}` is defined by the [ISO-6399-1](https://en.wikipedia.org/wiki/List_of_ISO_639-1_codes) (2 letters) standard and `{ext}` is the file extension. Captions files without a language code will be labeled as Unknown in the video player but will work fine.

Captions in the language of the browser are turned on when a scene opens. Another language, or none, can be chosen in the settings under Interface > Scene Player > Caption language.

The style of captions can be changed in the player, with `captions settings` in the captions menu. Pressing `Done` saves it in this browser.

Scenes with captions can be filtered with the `captions` criterion.

> **⚠️ Note:** If the caption file was added after the scene was initially added during scan, you will need to run a Selective scan task for it to show up.
