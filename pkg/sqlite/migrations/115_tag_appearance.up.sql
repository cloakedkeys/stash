ALTER TABLE `tags` ADD COLUMN `color` text;
ALTER TABLE `tags` ADD COLUMN `hide_from_pickers` boolean NOT NULL DEFAULT '0';

-- what a tag is meant for. Without rows, it's for everything
CREATE TABLE `tag_object_types` (
  `tag_id` integer NOT NULL REFERENCES `tags`(`id`) ON DELETE CASCADE,
  `object_type` varchar(255) NOT NULL,
  PRIMARY KEY (`tag_id`, `object_type`)
);
