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
CROSS JOIN LATERAL json_each(CASE
  WHEN json_typeof(u.config::json #> '{taggerConfig,fingerprintQueue}') = 'object'
  THEN u.config::json #> '{taggerConfig,fingerprintQueue}' ELSE '{}'::json END) q
CROSS JOIN LATERAL json_array_elements_text(CASE
  WHEN json_typeof(q.value) = 'array' THEN q.value ELSE '[]'::json END) item
JOIN scene_stash_ids s ON s.endpoint = q.key AND s.scene_id::text = item.value;
