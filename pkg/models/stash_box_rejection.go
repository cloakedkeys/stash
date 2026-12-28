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
}

type SceneStashBoxRejecter interface {
	RejectStashBoxMatch(ctx context.Context, sceneID int, endpoint, stashID string) error
	RestoreStashBoxMatch(ctx context.Context, sceneID int, endpoint, stashID string) (bool, error)
	MergeStashBoxRejections(ctx context.Context, destinationID int, sourceIDs []int) error
}

type SceneStashBoxRejectionReader interface {
	GetManyStashBoxRejections(ctx context.Context, ids []int) ([][]StashBoxRejection, error)
}
