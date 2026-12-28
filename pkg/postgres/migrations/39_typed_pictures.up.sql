-- DF-7: what kind each of a performer's other pictures is, and other
-- pictures for studios, the same shape as performer_images
ALTER TABLE performer_images ADD COLUMN kind TEXT;

CREATE TABLE studio_images (
  studio_id INTEGER NOT NULL REFERENCES studios(id) ON DELETE CASCADE,
  image_blob VARCHAR(255) NOT NULL REFERENCES blobs(checksum),
  position INTEGER NOT NULL,
  kind TEXT,
  PRIMARY KEY (studio_id, image_blob)
);

CREATE INDEX studio_images_image_blob_idx ON studio_images(image_blob);
