-- galleries in groups, as groups_audios
CREATE TABLE `groups_galleries` (
  `group_id` integer NOT NULL,
  `gallery_id` integer NOT NULL,
  `gallery_index` integer,
  foreign key(`group_id`) references `groups`(`id`) on delete cascade,
  foreign key(`gallery_id`) references `galleries`(`id`) on delete cascade,
  PRIMARY KEY(`group_id`, `gallery_id`)
);
CREATE INDEX `index_groups_galleries_on_gallery_id` on `groups_galleries` (`gallery_id`);
