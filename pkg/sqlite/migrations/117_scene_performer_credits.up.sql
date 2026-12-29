-- what one performer was in one scene: the name they were credited under, the
-- part they played and whether it was a main part. Null means not given.
ALTER TABLE `performers_scenes` ADD COLUMN `credited_as` text;
ALTER TABLE `performers_scenes` ADD COLUMN `role` text;
ALTER TABLE `performers_scenes` ADD COLUMN `main` boolean;

-- tags that apply to one performer in one scene. There's no key to point at on
-- performers_scenes, so the store removes a performer's rows here when the
-- performer leaves the scene
CREATE TABLE `performers_scenes_tags` (
  `scene_id` integer NOT NULL,
  `performer_id` integer NOT NULL,
  `tag_id` integer NOT NULL,
  foreign key(`scene_id`) references `scenes`(`id`) on delete CASCADE,
  foreign key(`performer_id`) references `performers`(`id`) on delete CASCADE,
  foreign key(`tag_id`) references `tags`(`id`) on delete CASCADE,
  PRIMARY KEY (`scene_id`, `performer_id`, `tag_id`)
);
CREATE INDEX `performers_scenes_tags_tag_idx` ON `performers_scenes_tags` (`tag_id`);
CREATE INDEX `performers_scenes_tags_performer_idx` ON `performers_scenes_tags` (`performer_id`, `tag_id`);
