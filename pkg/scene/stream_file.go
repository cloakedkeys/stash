package scene

import (
	"github.com/stashapp/stash/pkg/models"
)

// WithFile returns a copy of the scene with another one of its files as the
// primary one, to stream that file. The scene itself doesn't change. The files
// of the scene must be loaded. Returns nil if the file isn't one of them.
func WithFile(s *models.Scene, fileID models.FileID) *models.Scene {
	files := s.Files.List()
	for i, f := range files {
		if f.ID != fileID {
			continue
		}

		ret := *s
		// the primary file is the first one
		ordered := append([]*models.VideoFile{f}, files[:i]...)
		ret.Files = models.NewRelatedVideoFiles(append(ordered, files[i+1:]...))
		ret.PrimaryFileID = &f.ID
		ret.PrimaryFileDuration = f.Duration
		ret.Path = f.Path
		ret.OSHash = f.Fingerprints.GetString(models.FingerprintTypeOshash)
		ret.Checksum = f.Fingerprints.GetString(models.FingerprintTypeMD5)
		return &ret
	}

	return nil
}
