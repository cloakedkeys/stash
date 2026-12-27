package models

import "context"

// ScenePair is two scenes in no particular order. The lower ID is first, so
// that two scenes always make the same pair.
type ScenePair [2]int

func NewScenePair(a, b int) ScenePair {
	if a > b {
		a, b = b, a
	}
	return ScenePair{a, b}
}

// ScenePairFilter returns a function that returns true for the scenes of any of
// the pairs.
func ScenePairFilter(pairs []ScenePair) func(a, b int) bool {
	has := make(map[ScenePair]bool, len(pairs))
	for _, p := range pairs {
		has[p] = true
	}
	return func(a, b int) bool { return has[NewScenePair(a, b)] }
}

// SceneDuplicateRejecter stores which scenes aren't duplicates of each other.
type SceneDuplicateRejecter interface {
	RejectDuplicates(ctx context.Context, pairs []ScenePair) (int, error)
	RestoreDuplicates(ctx context.Context, pairs []ScenePair) (int, error)
	MergeDuplicateRejections(ctx context.Context, destinationID int, sourceIDs []int) error
}

// SceneDuplicateRejectionReader reads which scenes aren't duplicates.
type SceneDuplicateRejectionReader interface {
	GetDuplicateRejections(ctx context.Context) ([]ScenePair, error)
	GetManyNotDuplicateOf(ctx context.Context, ids []int) ([][]int, error)
}
