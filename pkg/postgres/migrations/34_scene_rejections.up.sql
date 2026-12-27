-- scenes that aren't duplicates of each other. A pair is stored once, the lower
-- id first
CREATE TABLE scene_duplicate_rejections (
  scene_id integer NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
  other_scene_id integer NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
  created_at timestamp with time zone NOT NULL,
  PRIMARY KEY (scene_id, other_scene_id),
  CHECK (scene_id < other_scene_id)
);
CREATE INDEX index_scene_duplicate_rejections_on_other ON scene_duplicate_rejections (other_scene_id);

-- stash-box scenes that aren't this scene. reported_fingerprints is a JSON list
-- of what was sent to the stash-box, or null
CREATE TABLE scene_stash_box_rejections (
  scene_id integer NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
  endpoint varchar(2048) NOT NULL,
  stash_id text NOT NULL,
  reported_fingerprints text,
  created_at timestamp with time zone NOT NULL,
  PRIMARY KEY (scene_id, endpoint, stash_id)
);
CREATE INDEX index_scene_stash_box_rejections_on_remote ON scene_stash_box_rejections (endpoint, stash_id);
