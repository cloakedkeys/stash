-- performers in a marker, apart from the performers of its scene
CREATE TABLE scene_markers_performers (
  scene_marker_id integer NOT NULL REFERENCES scene_markers(id) ON DELETE CASCADE,
  performer_id integer NOT NULL REFERENCES performers(id) ON DELETE CASCADE,
  PRIMARY KEY (scene_marker_id, performer_id)
);
CREATE INDEX scene_markers_performers_performer_idx ON scene_markers_performers (performer_id);

-- each user's own rating and O-count of a marker
CREATE TABLE scene_markers_user_data (
  scene_marker_id integer NOT NULL REFERENCES scene_markers(id) ON DELETE CASCADE,
  user_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  rating smallint,
  o_counter integer NOT NULL DEFAULT 0,
  PRIMARY KEY (scene_marker_id, user_id)
);
CREATE INDEX index_scene_markers_user_data_on_user_id ON scene_markers_user_data (user_id);
