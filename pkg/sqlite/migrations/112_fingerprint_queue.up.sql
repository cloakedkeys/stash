CREATE TABLE pending_fingerprint_submissions (
  user_id integer NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  endpoint text NOT NULL,
  scene_id integer NOT NULL,
  PRIMARY KEY (user_id, endpoint, scene_id),
  FOREIGN KEY (scene_id, endpoint) REFERENCES scene_stash_ids(scene_id, endpoint) ON DELETE CASCADE
);
CREATE INDEX pending_fingerprint_match ON pending_fingerprint_submissions (scene_id, endpoint);

-- Only import choices saved by this user. A shared fallback configuration
-- doesn't identify an owner and must not populate other people's queues.
INSERT INTO pending_fingerprint_submissions (user_id, endpoint, scene_id)
SELECT DISTINCT u.user_id, s.endpoint, s.scene_id
FROM user_ui_config u
JOIN json_each(CASE WHEN json_valid(u.config) THEN u.config ELSE '{}' END, '$.taggerConfig.fingerprintQueue') q
JOIN json_each(CASE WHEN q.type = 'array' THEN q.value ELSE '[]' END) item
JOIN scene_stash_ids s ON s.endpoint = q.key AND CAST(s.scene_id AS TEXT) = CAST(item.value AS TEXT)
WHERE item.type IN ('text', 'integer');
