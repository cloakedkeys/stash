# Auto tag

Auto tag automatically assigns Performers, Studios, and Tags to your media based on their names found in file paths or filenames. This task works for scenes, images, and galleries.

This task is part of the advanced settings mode.

## Rules

> **⚠️ Important:** Auto tag only works for names that already exist in your Stash database. It does not create new Performers, Studios, or Tags.

 - Multi-word names are matched when words appear in order and are separated by any of these characters: `.`, `-`, `_`, or whitespace. These separators are treated as word boundaries.
 - Matching is case-insensitive but requires complete words within word boundaries. Partial words or misspelled words will not match.
 - Performer aliases are only matched if **Use performer aliases** is turned on. This also skips names inside longer matches: with the performers "Jane Doe" and "Mary Major" (alias "Jane"), `Jane Doe.mp4` only gets Jane Doe. If several performers have the same alias, all of them are added.
 - **Dates** sets the date in the name of a file, folder or zip file, if there's no date yet. It has to start with the year in four digits, followed by the month and the day: `2020-01-05`, `2020.01.05`, `2020_01_05`, `2020 01 05` or `20200105`. If a name has different dates, none is used. A [locked](/help/LockedFields.md) date isn't changed.
 - On the page of a performer with aliases, Auto Tag asks whether to look for them as well.

### Examples (performer "Jane Doe")

**Matches:**

| Example | Explanation |
|---|---|
| `Jane.Doe.1.mp4` | Dot as separator. |
| `Jane_Doe.2.mp4` | Underscore as separator. |
| `Jane-Doe.3.mp4` | Hyphen as separator. |
| `Jane Doe.4.mp4` | Whitespace as separator. |
| `Mary-Jane-Doe` | Extra characters around word boundaries are allowed. |
| `Jane-Doe_n` | Extra characters around word boundaries are allowed. |
| `[OF]jane doe` | Extra characters around word boundaries are allowed. |

**Does not match:**

| Example | Explanation |
|---|---|
| `Maryjane-Doe` | Combined words without separator. |
| `Jane-Doen` | Spelling mismatch. |

### Organized flag

Scenes, images, and galleries that have the Organized flag added to them will not be modified by Auto tag. You can also use Organized flag status as a filter.

Auto tag does not change a scene's [locked](/help/LockedFields.md) performers, tags or studio.

Studios, performers and tags also support the Organized flag, however it is purely informational. It serves as an indicator for the user, for example that a studio's collection is complete, and does not affect Auto tag behavior. The Ignore Auto tag flag should be used to exclude them from Auto tag.

### Ignore auto tag flag

Performers or Tags that have Ignore Auto tag flag added to them will be skipped by the Auto tag task.

## Running task

- **Auto tag:** You can run the Auto tag task on your entire library from the Tasks page.
- **Selective auto tag:** You can run the Auto tag task on specific directories from the Tasks page.
- **Individual pages:** You can run Auto tag tasks for specific Performers, Studios, and Tags from their respective pages.

### Disable the confirmation warning

A confirmation warning is shown before the auto tag task runs. If you use auto tag frequently, you can disable this warning by ticking the **Don't show this warning again** checkbox on the warning dialog, or by enabling **Settings** > **Tasks** > **Auto tag** > **Disable auto-tag warning**.
