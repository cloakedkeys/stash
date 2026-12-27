# Dupe checker

[The dupe checker](/sceneDuplicateChecker) searches your collection for scenes that are perceptually similar. This means that the files don't need to be identical, and will be identified even with different bitrates, resolutions, and intros/outros.

To only see the groups of duplicates with a certain scene, click `Similar scenes` in its File Info tab.

To achieve this stash needs to generate what's called a phash, or perceptual hash. Similar to sprite generation stash will generate a set of 25 images from fixed points in the scene. These images will be stitched together, and then hashed using the phash algorithm. The phash can then be used to find scenes that are the same or similar to others in the database. Phash generation can be run during scan, or as a separate task. 

> **⚠️ Note:** Generation can take a while due to the work involved with extracting screenshots.

The dupe checker can be run with four different levels of accuracy. `Exact` looks for scenes that have exactly the same phash. This is a fast and accurate operation that should not yield any false positives except in very rare cases. The other accuracy levels look for duplicate files within a set distance of each other. This means the scenes don't have exactly the same phash, but are very similar. `High` and `Medium` should still yield very good results with few or no false positives. `Low` is likely to produce some false positives, but might still be useful for finding dupes.

> **⚠️ Note:** To generate a pHash Stash requires an uncorrupted file. If any errors are encountered during sprite generation the pHash will not be generated. This is to prevent false positives.

## Scene filter

The `Scene Filter` limits the check to scenes that match a filter, using the same filter options as the scenes list. Only matching scenes are compared with each other, so a scene left out by the filter never appears in a group. For example:

- **Organized** set to false leaves out scenes you have already organized. Note that an organized scene is also left out as a match, so a new copy of a scene you have already organized will not be found.
- **Path** with `excludes` leaves out a folder.
- **Tags** with `includes` checks only scenes with a tag; with `excludes` it leaves out scenes with a tag. To hide a scene you know is not a duplicate, give it a tag such as `Not a duplicate` and exclude that tag. Note that this hides the scene from every group, not just from one pair.
- **Duration** greater than a few seconds leaves out short clips.

Saved scene filters can be loaded from the filter dialog. The filter is kept in the page address, so it survives a reload. The search text of a saved filter is not used here. `Save…` in the dialog saves a scenes filter with only the criteria, so saving over an existing filter drops its search text and sort.

## Selecting duplicates

The `Select Options…` dropdown provides shortcuts for bulk-selecting files across every duplicate group on the current page. Each option selects every file in a group *except* the one to keep, so the selection can be reviewed and then deleted:

- **Largest file** and **highest resolution** keep the largest file, or the file with the highest resolution.
- **Oldest / youngest** keep the file with the oldest or youngest modification time.
- **Preferred codec** keeps the file matching the codec chosen in the `Preferred Video Codec` dropdown, which lists the codecs detected among the current duplicate results. Groups that contain no file with the preferred codec are left untouched, so nothing is selected when there is no matching file to keep.

The `Only select if all codecs match in the duplicate group` checkbox is a safety option for the size, resolution and age selections: when enabled, groups whose files use different codecs are skipped, so you don't accidentally select a file that was encoded with a different codec. It does not apply to the preferred-codec selection, which is codec-aware by design.

## Scenes that aren't duplicates

If scenes look alike but aren't duplicates, press **Not duplicates** in the first row of their group. They're then left out, however you search. If you tick some scenes first, only these are separated from the rest of the group.

This is remembered for each pair of scenes. In a group of three, if one pair is marked, all three are still shown, because the third one may match both.

To take it back, press **Undo** in the message, or use **Show scenes that were marked as not duplicates** and then **Restore**. The edit tab of a scene also lists what it isn't a duplicate of.
