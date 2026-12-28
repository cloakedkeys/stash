-- what one performer was in one scene: the name they were credited under, the
-- part they played and whether it was a main part. Null means not given.
ALTER TABLE performers_scenes ADD COLUMN credited_as text;
ALTER TABLE performers_scenes ADD COLUMN role text;
ALTER TABLE performers_scenes ADD COLUMN main boolean;

-- tags that apply to one performer in one scene. The store removes a
-- performer's rows here when the performer leaves the scene, as on SQLite
CREATE TABLE performers_scenes_tags (
  scene_id integer NOT NULL REFERENCES scenes(id) ON DELETE CASCADE,
  performer_id integer NOT NULL REFERENCES performers(id) ON DELETE CASCADE,
  tag_id integer NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (scene_id, performer_id, tag_id)
);
CREATE INDEX performers_scenes_tags_tag_idx ON performers_scenes_tags (tag_id);
CREATE INDEX performers_scenes_tags_performer_idx ON performers_scenes_tags (performer_id, tag_id);
