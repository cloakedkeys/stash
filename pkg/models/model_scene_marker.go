package models

import (
	"context"
	"time"
)

type SceneMarker struct {
	ID           int       `json:"id"`
	Title        string    `json:"title"`
	Seconds      float64   `json:"seconds"`
	EndSeconds   *float64  `json:"end_seconds"`
	PrimaryTagID int       `json:"primary_tag_id"`
	SceneID      int       `json:"scene_id"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	// PerformerIDs are the performers in the marker, apart from the performers of its scene.
	PerformerIDs RelatedIDs `json:"performer_ids"`

	// The current user's rating, in the 1-100 scale, and O-count of the marker.
	Rating   *int `json:"rating"`
	OCounter int  `json:"o_counter"`
}

func NewSceneMarker() SceneMarker {
	currentTime := time.Now()
	return SceneMarker{
		CreatedAt: currentTime,
		UpdatedAt: currentTime,
	}
}

// LoadPerformerIDs loads the marker's own performers.
func (s *SceneMarker) LoadPerformerIDs(ctx context.Context, l PerformerIDLoader) error {
	return s.PerformerIDs.load(func() ([]int, error) {
		return l.GetPerformerIDs(ctx, s.ID)
	})
}

// SceneMarkerPartial represents part of a SceneMarker object.
// It is used to update the database entry.
type SceneMarkerPartial struct {
	Title        OptionalString
	Seconds      OptionalFloat64
	EndSeconds   OptionalFloat64
	PrimaryTagID OptionalInt
	TagIDs       *UpdateIDs
	PerformerIDs *UpdateIDs
	// the current user's rating, in the 1-100 scale, and O-count
	Rating    OptionalInt
	OCounter  OptionalInt
	SceneID   OptionalInt
	CreatedAt OptionalTime
	UpdatedAt OptionalTime
}

func NewSceneMarkerPartial() SceneMarkerPartial {
	currentTime := time.Now()
	return SceneMarkerPartial{
		UpdatedAt: NewOptionalTime(currentTime),
	}
}
