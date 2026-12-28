package stashbox

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vektah/gqlparser/v2/ast"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	pkgscene "github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/stashbox/graphql"
)

// WrongMatchReport is what reporting a wrong match did.
type WrongMatchReport struct {
	Reported []models.ReportedFingerprint
	// why nothing, or not everything, was reported
	Note string
}

func (c Client) name() string {
	if c.box.Name != "" {
		return c.box.Name
	}
	return c.box.Endpoint
}

// wrongMatchFingerprints returns the fingerprints of the scene's files that
// can be voted on: the stash-box scene has each exactly, with a submission.
func wrongMatchFingerprints(scene *models.Scene, remote []*graphql.FingerprintFragment) []*graphql.FingerprintInput {
	has := map[[2]string]bool{}
	for _, fp := range remote {
		if fp != nil && fp.Submissions > 0 {
			has[[2]string{string(fp.Algorithm), fp.Hash}] = true
		}
	}

	var ret []*graphql.FingerprintInput
	for _, f := range scene.Files.List() {
		if f.Duration == 0 {
			continue
		}
		for _, fp := range fileFingerprintsToInputGraphQL(f.Fingerprints, int(f.Duration)) {
			if has[[2]string{string(fp.Algorithm), fp.Hash}] {
				ret = appendFingerprintUnique(ret, fp)
			}
		}
	}
	return ret
}

// ReportWrongMatch votes each fingerprint of the scene that the stash-box
// scene has exactly as INVALID. Nothing that goes wrong stops the caller: it
// is said in the note. The scene's files must be loaded.
func (c Client) ReportWrongMatch(ctx context.Context, scene *models.Scene, stashID string) WrongMatchReport {
	// its fingerprints are the whole file's, as for submitting them
	if pkgscene.HasRange(scene) {
		return WrongMatchReport{Note: "This scene is part of a file, and the file's fingerprints aren't the scene's own, so nothing was reported."}
	}

	remote, err := c.client.FindSceneByID(ctx, stashID)
	if err != nil {
		logger.Warnf("Getting stash-box scene %s from %s to report it: %v", stashID, c.box.Endpoint, err)
		return WrongMatchReport{Note: fmt.Sprintf("Couldn't get the scene from %s, so nothing was reported: %v", c.name(), err)}
	}
	if remote == nil || remote.FindScene == nil {
		return WrongMatchReport{Note: fmt.Sprintf("%s doesn't have this scene any more, so nothing was reported.", c.name())}
	}

	fingerprints := wrongMatchFingerprints(scene, remote.FindScene.Fingerprints)
	if len(fingerprints) == 0 {
		return WrongMatchReport{Note: "None of this scene's fingerprints are on the stash-box scene exactly, so there was nothing to report. A match found by a similar phash can't be reported."}
	}

	var ret WrongMatchReport
	failed := 0
	var firstErr error
	for _, fp := range fingerprints {
		err := c.vote(ctx, stashID, fp, graphql.FingerprintSubmissionTypeInvalid)
		if err == nil {
			ret.Reported = append(ret.Reported, models.ReportedFingerprint{Algorithm: string(fp.Algorithm), Hash: fp.Hash, Duration: fp.Duration})
			continue
		}
		if isVoteUnsupportedError(err) {
			return WrongMatchReport{Note: fmt.Sprintf("%s doesn't accept votes on fingerprints, so nothing was reported. It may be an older version.", c.name())}
		}
		logger.Warnf("Reporting fingerprint %s of scene %s to %s: %v", fp.Hash, stashID, c.box.Endpoint, err)
		failed++
		if firstErr == nil {
			firstErr = err
		}
	}

	if failed > 0 {
		ret.Note = fmt.Sprintf("%d of %d fingerprints couldn't be reported to %s: %v", failed, len(fingerprints), c.name(), firstErr)
	}
	return ret
}

// WithdrawReport takes back the votes of ReportWrongMatch. It tries each,
// and returns an error if any failed.
func (c Client) WithdrawReport(ctx context.Context, stashID string, reported []models.ReportedFingerprint) error {
	failed := 0
	var firstErr error
	for _, r := range reported {
		fp := &graphql.FingerprintInput{Algorithm: graphql.FingerprintAlgorithm(r.Algorithm), Hash: r.Hash, Duration: r.Duration}
		if err := c.vote(ctx, stashID, fp, graphql.FingerprintSubmissionTypeRemove); err != nil {
			logger.Warnf("Taking back the report of fingerprint %s of scene %s on %s: %v", r.Hash, stashID, c.box.Endpoint, err)
			failed++
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	if failed > 0 {
		return fmt.Errorf("%d of %d reported fingerprints couldn't be taken back on %s: %w", failed, len(reported), c.name(), firstErr)
	}
	return nil
}

// vote sends one vote through the single submitFingerprint mutation. The
// batch mutation has no vote. Requests go through the endpoint's limiter.
func (c Client) vote(ctx context.Context, stashID string, fp *graphql.FingerprintInput, vote graphql.FingerprintSubmissionType) error {
	result, err := c.client.SubmitFingerprint(ctx, graphql.FingerprintSubmission{
		SceneID:     stashID,
		Fingerprint: fp,
		Vote:        &vote,
	})
	if err != nil {
		return err
	}
	if !result.GetSubmitFingerprint() {
		return errors.New("the stash-box didn't accept it")
	}
	return nil
}

// isVoteUnsupportedError reports whether the stash-box doesn't know the
// vote field, as older versions don't.
func isVoteUnsupportedError(err error) bool {
	gqlErrs, _ := graphqlErrors(err)
	for _, e := range gqlErrs {
		msg := strings.ToLower(e.Message)
		unknown := strings.Contains(msg, "not defined") || strings.Contains(msg, "unknown field") || strings.Contains(msg, "unknown type")
		if !unknown {
			continue
		}
		// gqlgen names the field in the path, as variable.input.vote, not in
		// the message
		if strings.Contains(msg, "vote") || pathEndsWith(e.Path, "vote") {
			return true
		}
	}
	return false
}

func pathEndsWith(path ast.Path, name string) bool {
	if len(path) == 0 {
		return false
	}
	last, ok := path[len(path)-1].(ast.PathName)
	return ok && string(last) == name
}
