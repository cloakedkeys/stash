package models

import (
	"context"
	"time"
)

// StashBoxRejection is a stash-box scene that a scene isn't, although the
// stash-box may return it as a match.
type StashBoxRejection struct {
	Endpoint  string    `json:"endpoint"`
	StashID   string    `json:"stash_id"`
	CreatedAt time.Time `json:"created_at"`
	// the fingerprints voted invalid on the stash-box, so that they can be
	// taken back
	ReportedFingerprints []ReportedFingerprint `json:"-"`
}

// Reported returns whether the wrong match was reported to the stash-box.
func (r StashBoxRejection) Reported() bool {
	return len(r.ReportedFingerprints) > 0
}

// ReportedFingerprint is a fingerprint voted on, as it was sent.
type ReportedFingerprint struct {
	Algorithm string `json:"algorithm"`
	Hash      string `json:"hash"`
	Duration  int    `json:"duration"`
}

type SceneStashBoxRejecter interface {
	RejectStashBoxMatch(ctx context.Context, sceneID int, endpoint, stashID string) error
	RestoreStashBoxMatch(ctx context.Context, sceneID int, endpoint, stashID string) (bool, error)
	// SetStashBoxMatchReport stores which fingerprints were reported for a
	// rejection. None clears it. It returns false if there is no such
	// rejection.
	SetStashBoxMatchReport(ctx context.Context, sceneID int, endpoint, stashID string, reported []ReportedFingerprint) (bool, error)
	MergeStashBoxRejections(ctx context.Context, destinationID int, sourceIDs []int) error
}

type SceneStashBoxRejectionReader interface {
	GetManyStashBoxRejections(ctx context.Context, ids []int) ([][]StashBoxRejection, error)
}
