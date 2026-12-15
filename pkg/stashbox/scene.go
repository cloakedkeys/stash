package stashbox

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Yamashou/gqlgenc/clientv2"
	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	pkgscene "github.com/stashapp/stash/pkg/scene"
	"github.com/stashapp/stash/pkg/scraper"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/stashbox/graphql"
	"github.com/stashapp/stash/pkg/utils"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// QueryScene queries stash-box for scenes using a query string.
func (c Client) QueryScene(ctx context.Context, queryStr string) ([]*models.ScrapedScene, error) {
	scenes, err := c.client.SearchScene(ctx, queryStr)
	if err != nil {
		return nil, err
	}

	sceneFragments := scenes.SearchScene

	var ret []*models.ScrapedScene
	var ignoredTags []string
	for _, s := range sceneFragments {
		ss, err := c.sceneFragmentToScrapedScene(ctx, s)
		if err != nil {
			return nil, err
		}

		var thisIgnoredTags []string
		ss.Tags, thisIgnoredTags = scraper.FilterTags(c.excludeTagRE, ss.Tags)
		ignoredTags = sliceutil.AppendUniques(ignoredTags, thisIgnoredTags)

		ret = append(ret, ss)
	}

	scraper.LogIgnoredTags(ignoredTags)

	return ret, nil
}

// FindStashBoxScenesByFingerprints queries stash-box for a scene using the
// scene's MD5/OSHASH checksum, or PHash.
func (c Client) FindSceneByFingerprints(ctx context.Context, fps models.Fingerprints) ([]*models.ScrapedScene, error) {
	res, err := c.FindScenesByFingerprints(ctx, []models.Fingerprints{fps})
	if len(res) > 0 {
		return res[0], err
	}
	return nil, err
}

// FindScenesByFingerprints queries stash-box for scenes using every
// scene's MD5/OSHASH checksum, or PHash, and returns results in the same order
// as the input slice.
func (c Client) FindScenesByFingerprints(ctx context.Context, fps []models.Fingerprints) ([][]*models.ScrapedScene, error) {
	var fingerprints [][]*graphql.FingerprintQueryInput

	for _, fp := range fps {
		fingerprints = append(fingerprints, convertFingerprints(fp))
	}

	return c.findScenesByFingerprints(ctx, fingerprints)
}

func convertFingerprints(fps models.Fingerprints) []*graphql.FingerprintQueryInput {
	var ret []*graphql.FingerprintQueryInput

	for _, f := range fps {
		var i = &graphql.FingerprintQueryInput{}
		switch f.Type {
		case models.FingerprintTypeMD5:
			i.Algorithm = graphql.FingerprintAlgorithmMd5
			i.Hash = f.String()
		case models.FingerprintTypeOshash:
			i.Algorithm = graphql.FingerprintAlgorithmOshash
			i.Hash = f.String()
		case models.FingerprintTypePhash:
			i.Algorithm = graphql.FingerprintAlgorithmPhash
			i.Hash = utils.PhashToString(f.Int64())
		default:
			continue
		}

		if !i.Algorithm.IsValid() {
			continue
		}

		ret = append(ret, i)
	}

	return ret
}

func (c Client) findScenesByFingerprints(ctx context.Context, scenes [][]*graphql.FingerprintQueryInput) ([][]*models.ScrapedScene, error) {
	var results [][]*models.ScrapedScene

	// filter out nils
	var validScenes [][]*graphql.FingerprintQueryInput
	for _, s := range scenes {
		if len(s) > 0 {
			validScenes = append(validScenes, s)
		}
	}

	var ignoredTags []string

	for i := 0; i < len(validScenes); i += 40 {
		end := i + 40
		if end > len(validScenes) {
			end = len(validScenes)
		}
		asked := end - i
		scenes, err := c.client.FindScenesBySceneFingerprints(ctx, validScenes[i:end])

		if err != nil {
			return nil, err
		}

		// stash-box returns one result list per scene, in the order asked.
		// If the count is wrong, there's no telling which list belongs to
		// which scene, so every scene in this request is treated as having
		// no match rather than risk giving a scene another scene's match.
		// The placeholders keep later requests' results on their own scenes.
		returned := scenes.FindScenesBySceneFingerprints
		if len(returned) != asked {
			logger.Warnf("stash-box returned %d result lists for %d scenes; treating every scene in this request as unmatched", len(returned), asked)
			for j := 0; j < asked; j++ {
				results = append(results, nil)
			}
			continue
		}

		for _, sceneFragments := range returned {
			var sceneResults []*models.ScrapedScene
			for _, scene := range sceneFragments {
				ss, err := c.sceneFragmentToScrapedScene(ctx, scene)
				if err != nil {
					return nil, err
				}

				var thisIgnoredTags []string
				ss.Tags, thisIgnoredTags = scraper.FilterTags(c.excludeTagRE, ss.Tags)
				ignoredTags = sliceutil.AppendUniques(ignoredTags, thisIgnoredTags)

				sceneResults = append(sceneResults, ss)
			}
			results = append(results, sceneResults)
		}
	}

	scraper.LogIgnoredTags(ignoredTags)

	// repopulate the results to be the same order as the input
	ret := make([][]*models.ScrapedScene, len(scenes))
	upTo := 0

	for i, v := range scenes {
		if len(v) > 0 {
			ret[i] = results[upTo]
			upTo++
		}
	}

	return ret, nil
}

func (c Client) sceneFragmentToScrapedScene(ctx context.Context, s *graphql.SceneFragment) (*models.ScrapedScene, error) {
	stashID := s.ID

	ss := &models.ScrapedScene{
		Title:          s.Title,
		Code:           s.Code,
		Date:           s.Date,
		ProductionDate: s.ProductionDate,
		Details:        s.Details,
		Director:       s.Director,
		URL:            findURL(s.Urls, "STUDIO"),
		Duration:       s.Duration,
		RemoteSiteID:   &stashID,
		Fingerprints:   getFingerprints(s),
		// Image
		// stash_id
	}

	for _, u := range s.Urls {
		ss.URLs = append(ss.URLs, u.URL)
	}

	if len(ss.URLs) > 0 {
		ss.URL = &ss.URLs[0]
	}

	if len(s.Images) > 0 {
		// TODO - #454 code sorts images by aspect ratio according to a wanted
		// orientation. I'm just grabbing the first for now
		ss.Image = getFirstImage(ctx, c.httpClient, s.Images)
	}

	ss.URLs = make([]string, len(s.Urls))
	for i, u := range s.Urls {
		ss.URLs[i] = u.URL
	}

	if s.Studio != nil {
		ss.Studio = studioFragmentToScrapedStudio(*s.Studio)
	}

	for _, p := range s.Performers {
		sp := performerFragmentToScrapedPerformer(*p.Performer)
		ss.Performers = append(ss.Performers, sp)
	}

	for _, t := range s.Tags {
		ss.Tags = append(ss.Tags, tagFragmentToScrapedTag(*t))
	}

	return ss, nil
}

func getFirstImage(ctx context.Context, client *http.Client, images []*graphql.ImageFragment) *string {
	ret, err := fetchImage(ctx, client, images[0].URL)
	if err != nil && !errors.Is(err, context.Canceled) {
		logger.Warnf("Error fetching image %s: %s", images[0].URL, err.Error())
	}

	return ret
}

func getFingerprints(scene *graphql.SceneFragment) []*models.StashBoxFingerprint {
	fingerprints := []*models.StashBoxFingerprint{}
	for _, fp := range scene.Fingerprints {
		fingerprint := models.StashBoxFingerprint{
			Algorithm:   fp.Algorithm.String(),
			Hash:        fp.Hash,
			Duration:    fp.Duration,
			Submissions: fp.Submissions,
		}
		fingerprints = append(fingerprints, &fingerprint)
	}
	return fingerprints
}

type SceneDraft struct {
	// Files, URLs, StashIDs must be loaded
	Scene *models.Scene
	// StashIDs must be loaded
	Performers []*models.Performer
	// StashIDs must be loaded
	Studio *models.Studio
	// StashIDs must be loaded
	Tags  []*models.Tag
	Cover []byte
}

func (c Client) SubmitSceneDraft(ctx context.Context, d SceneDraft) (*string, error) {
	draft := newSceneDraftInput(d, c.box.Endpoint)
	var image io.Reader

	if len(d.Cover) > 0 {
		image = bytes.NewReader(d.Cover)
	}

	var id *string
	var ret graphql.SubmitSceneDraft
	err := c.submitDraft(ctx, graphql.SubmitSceneDraftDocument, draft, image, &ret)
	id = ret.SubmitSceneDraft.ID

	return id, err

	// ret, err := c.client.SubmitSceneDraft(ctx, draft, uploadImage(image))
	// if err != nil {
	// 	return nil, err
	// }

	// id := ret.SubmitSceneDraft.ID
	// return id, nil
}

func newSceneDraftInput(d SceneDraft, endpoint string) graphql.SceneDraftInput {
	scene := d.Scene

	draft := graphql.SceneDraftInput{}

	if scene.Title != "" {
		draft.Title = &scene.Title
	}
	if scene.Code != "" {
		draft.Code = &scene.Code
	}
	if scene.Details != "" {
		draft.Details = &scene.Details
	}
	if scene.Director != "" {
		draft.Director = &scene.Director
	}
	draft.Urls = scene.URLs.List()

	if scene.Date != nil {
		v := scene.Date.String()
		draft.Date = &v
	}

	if scene.ProductionDate != nil {
		v := scene.ProductionDate.String()
		draft.ProductionDate = &v
	}

	if d.Studio != nil {
		studio := d.Studio

		studioDraft := graphql.DraftEntityInput{
			Name: studio.Name,
		}

		stashIDs := studio.StashIDs.List()
		for _, stashID := range stashIDs {
			c := stashID
			if stashID.Endpoint == endpoint {
				studioDraft.ID = &c.StashID
				break
			}
		}
		draft.Studio = &studioDraft
	}

	fingerprints := []*graphql.FingerprintInput{}

	for _, f := range scene.Files.List() {
		duration := f.Duration

		if duration != 0 {
			fingerprints = appendFingerprintsUnique(fingerprints, fileFingerprintsToInputGraphQL(f.Fingerprints, int(duration))...)
		}
	}
	draft.Fingerprints = fingerprints

	scenePerformers := d.Performers

	inputPerformers := []*graphql.DraftEntityInput{}
	for _, p := range scenePerformers {
		performerDraft := graphql.DraftEntityInput{
			Name: p.Name,
		}

		stashIDs := p.StashIDs.List()
		for _, stashID := range stashIDs {
			c := stashID
			if stashID.Endpoint == endpoint {
				performerDraft.ID = &c.StashID
				break
			}
		}

		inputPerformers = append(inputPerformers, &performerDraft)
	}
	draft.Performers = inputPerformers

	var tags []*graphql.DraftEntityInput
	sceneTags := d.Tags
	for _, tag := range sceneTags {
		tagDraft := graphql.DraftEntityInput{Name: tag.Name}

		stashIDs := tag.StashIDs.List()
		for _, stashID := range stashIDs {
			if stashID.Endpoint == endpoint {
				tagDraft.ID = &stashID.StashID
				break
			}
		}

		tags = append(tags, &tagDraft)
	}
	draft.Tags = tags

	stashIDs := scene.StashIDs.List()
	var stashID *string
	for _, v := range stashIDs {
		if v.Endpoint == endpoint {
			vv := v.StashID
			stashID = &vv
			break
		}
	}
	draft.ID = stashID

	return draft
}

func fileFingerprintsToInputGraphQL(fps models.Fingerprints, duration int) []*graphql.FingerprintInput {
	var ret []*graphql.FingerprintInput

	for _, f := range fps {
		var i = &graphql.FingerprintInput{
			Duration: duration,
		}
		switch f.Type {
		case models.FingerprintTypeMD5:
			i.Algorithm = graphql.FingerprintAlgorithmMd5
			i.Hash = f.String()
		case models.FingerprintTypeOshash:
			i.Algorithm = graphql.FingerprintAlgorithmOshash
			i.Hash = f.String()
		case models.FingerprintTypePhash:
			i.Algorithm = graphql.FingerprintAlgorithmPhash
			i.Hash = utils.PhashToString(f.Int64())
		default:
			continue
		}

		if !i.Algorithm.IsValid() {
			continue
		}

		ret = appendFingerprintUnique(ret, i)
	}

	return ret
}

const fingerprintBatchSize = 50

type FingerprintSubmissionResult struct {
	Total     int
	Succeeded int
	Failed    int
}

type FingerprintSubmissionProgress interface {
	SetTotal(total int)
	Increment()
}

type fingerprintSubmitter interface {
	SubmitFingerprint(ctx context.Context, input graphql.FingerprintSubmission, interceptors ...clientv2.RequestInterceptor) (*graphql.SubmitFingerprint, error)
	SubmitFingerprints(ctx context.Context, input []*graphql.FingerprintBatchSubmission, interceptors ...clientv2.RequestInterceptor) (*graphql.SubmitFingerprints, error)
}

func (c Client) SubmitFingerprints(ctx context.Context, scenes []*models.Scene, progress FingerprintSubmissionProgress) (*FingerprintSubmissionResult, error) {
	return submitFingerprints(ctx, c.client, c.collectFingerprints(scenes), progress)
}

func submitFingerprints(ctx context.Context, submitter fingerprintSubmitter, fingerprints []graphql.FingerprintSubmission, progress FingerprintSubmissionProgress) (*FingerprintSubmissionResult, error) {
	result := &FingerprintSubmissionResult{Total: len(fingerprints)}
	if progress != nil {
		progress.SetTotal(len(fingerprints))
	}
	if len(fingerprints) == 0 {
		return result, nil
	}

	// Try the batch mutation first, falling back to per-fingerprint submission
	// for stash-box instances that don't support it.
	useLegacy := false

	for i := 0; i < len(fingerprints); i += fingerprintBatchSize {
		end := i + fingerprintBatchSize
		if end > len(fingerprints) {
			end = len(fingerprints)
		}
		batch := fingerprints[i:end]

		if !useLegacy {
			supported, err := submitFingerprintBatch(ctx, submitter, batch, result)
			if err != nil {
				return result, err
			}
			if supported {
				incrementProgress(progress, len(batch))
				continue
			}

			// the stash-box instance doesn't support the batch mutation, so
			// fall back to submitting fingerprints individually from here on
			useLegacy = true
		}

		if err := submitFingerprintsLegacy(ctx, submitter, batch, result, progress); err != nil {
			return result, err
		}
	}

	return result, nil
}

func incrementProgress(progress FingerprintSubmissionProgress, n int) {
	if progress == nil {
		return
	}
	for i := 0; i < n; i++ {
		progress.Increment()
	}
}

func (c Client) collectFingerprints(scenes []*models.Scene) []graphql.FingerprintSubmission {
	endpoint := c.box.Endpoint

	var fingerprints []graphql.FingerprintSubmission

	for _, scene := range scenes {
		stashIDs := scene.StashIDs.List()
		sceneStashID := ""
		for _, stashID := range stashIDs {
			if stashID.Endpoint == endpoint {
				sceneStashID = stashID.StashID
			}
		}

		// a scene that's part of a file would send the whole file's fingerprints as its own
		if sceneStashID == "" || pkgscene.HasRange(scene) {
			continue
		}

		for _, f := range scene.Files.List() {
			duration := f.Duration

			if duration == 0 {
				continue
			}

			fps := fileFingerprintsToInputGraphQL(f.Fingerprints, int(duration))
			for _, fp := range fps {
				fingerprints = append(fingerprints, graphql.FingerprintSubmission{
					SceneID:     sceneStashID,
					Fingerprint: fp,
				})
			}
		}
	}

	return fingerprints
}
func submitFingerprintBatch(ctx context.Context, submitter fingerprintSubmitter, batch []graphql.FingerprintSubmission, result *FingerprintSubmissionResult) (supported bool, err error) {
	input := make([]*graphql.FingerprintBatchSubmission, len(batch))
	for i, fp := range batch {
		input[i] = &graphql.FingerprintBatchSubmission{
			SceneID:   fp.SceneID,
			Hash:      fp.Fingerprint.Hash,
			Algorithm: fp.Fingerprint.Algorithm,
			Duration:  fp.Fingerprint.Duration,
		}
	}

	resp, err := submitter.SubmitFingerprints(ctx, input)
	if err != nil {
		if isBatchUnsupportedError(err) {
			return false, nil
		}
		return true, err
	}

	for _, r := range resp.SubmitFingerprints {
		if r.Error != nil {
			result.Failed++
			logger.Errorf("Error submitting fingerprint %s for scene %s: %s", r.Hash, r.SceneID, *r.Error)
		} else {
			result.Succeeded++
		}
	}

	return true, nil
}
func submitFingerprintsLegacy(ctx context.Context, submitter fingerprintSubmitter, fingerprints []graphql.FingerprintSubmission, result *FingerprintSubmissionResult, progress FingerprintSubmissionProgress) error {
	for _, fingerprint := range fingerprints {
		_, err := submitter.SubmitFingerprint(ctx, fingerprint)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			result.Failed++
			logger.Errorf("Error submitting fingerprint %s for scene %s: %v", fingerprint.Fingerprint.Hash, fingerprint.SceneID, err)
		} else {
			result.Succeeded++
		}

		if progress != nil {
			progress.Increment()
		}
	}

	return nil
}
func isBatchUnsupportedError(err error) bool {
	var errResp *clientv2.ErrorResponse
	if !errors.As(err, &errResp) || errResp.GqlErrors == nil {
		return false
	}

	for _, gqlErr := range *errResp.GqlErrors {
		msg := gqlErr.Message
		if strings.Contains(msg, "FingerprintBatchSubmission") && strings.Contains(strings.ToLower(msg), "unknown type") {
			return true
		}
		if strings.Contains(msg, "submitFingerprints") &&
			(strings.Contains(msg, "Cannot query field") ||
				strings.Contains(msg, "Unknown field") ||
				strings.Contains(msg, "unknown field")) {
			return true
		}
	}

	return false
}

// MaxFingerprintBatch is the most fingerprints stash-box accepts in one submitFingerprints call.
const MaxFingerprintBatch = 1000

// FingerprintRejection is a fingerprint of a local scene that stash-box refused.
// Retry is set when the refusal may be temporary.
type FingerprintRejection struct {
	SceneID int
	Error   string
	Retry   bool
}

// sceneFingerprints returns the fingerprints of scene's files to submit.
// The scene's stash IDs and files must be loaded.
func (c Client) sceneFingerprints(scene *models.Scene) []*graphql.FingerprintBatchSubmission {
	// Apply the same rules as the existing explicit-ID submission path.
	// Part scenes must never send their whole file's fingerprints.
	fps := c.collectFingerprints([]*models.Scene{scene})
	ret := make([]*graphql.FingerprintBatchSubmission, 0, len(fps))
	for _, fp := range fps {
		ret = append(ret, &graphql.FingerprintBatchSubmission{
			SceneID:   fp.SceneID,
			Hash:      fp.Fingerprint.Hash,
			Algorithm: fp.Fingerprint.Algorithm,
			Duration:  fp.Fingerprint.Duration,
		})
	}
	return ret
}

// FingerprintCount returns how many fingerprints SubmitQueuedFingerprints sends for scene.
// The scene's stash IDs and files must be loaded.
func (c Client) FingerprintCount(scene *models.Scene) int {
	return len(c.sceneFingerprints(scene))
}

// SubmitQueuedFingerprints submits the file fingerprints of scenes matched to this stash-box,
// returning those it rejected. On error the outcome is unknown.
func (c Client) SubmitQueuedFingerprints(ctx context.Context, scenes []*models.Scene) ([]FingerprintRejection, error) {
	endpoint := c.box.Endpoint

	var fingerprints []*graphql.FingerprintBatchSubmission
	var localIDs []int // local scene ID of each fingerprint

	for _, scene := range scenes {
		for _, fp := range c.sceneFingerprints(scene) {
			fingerprints = append(fingerprints, fp)
			localIDs = append(localIDs, scene.ID)
		}
	}

	var rejections []FingerprintRejection

	for start := 0; start < len(fingerprints); start += MaxFingerprintBatch {
		end := min(start+MaxFingerprintBatch, len(fingerprints))
		batch := fingerprints[start:end]

		res, err := c.client.SubmitFingerprints(ctx, batch)
		if isBatchUnsupportedError(err) {
			logger.Debugf("stash-box %s does not support batch fingerprint submission, submitting individually", endpoint)
			single, err := c.submitFingerprintsSingly(ctx, fingerprints[start:], localIDs[start:])
			if err != nil {
				return nil, err
			}
			rejections = append(rejections, single...)
			logRejections(rejections)
			return rejections, nil
		}
		if err != nil {
			return nil, err
		}

		// map results back by stash-box scene and hash; result order is not guaranteed
		type fingerprintKey struct{ sceneID, hash string }
		byKey := make(map[fingerprintKey][]int)
		received := make(map[fingerprintKey]int)
		for i, fp := range batch {
			k := fingerprintKey{fp.SceneID, fp.Hash}
			byKey[k] = append(byKey[k], localIDs[start+i])
		}
		if res == nil || len(res.SubmitFingerprints) != len(batch) {
			return nil, errors.New("incomplete fingerprint submission response")
		}
		for _, r := range res.SubmitFingerprints {
			if r == nil {
				return nil, errors.New("missing fingerprint submission result")
			}
			key := fingerprintKey{r.SceneID, r.Hash}
			received[key]++
			if received[key] > len(byKey[key]) {
				return nil, errors.New("unexpected fingerprint submission response")
			}
			if r.Error == nil {
				continue
			}
			for _, id := range byKey[key] {
				rejections = append(rejections, FingerprintRejection{SceneID: id, Error: *r.Error})
			}
		}
	}

	logRejections(rejections)
	return rejections, nil
}

func logRejections(rejections []FingerprintRejection) {
	for _, rej := range rejections {
		logger.Warnf("Stash-box rejected fingerprint of scene %d: %s", rej.SceneID, rej.Error)
	}
}

// submitFingerprintsSingly submits fingerprints one at a time, for stash-boxes
// without submitFingerprints. localIDs holds the local scene ID of each fingerprint.
func (c Client) submitFingerprintsSingly(ctx context.Context, fingerprints []*graphql.FingerprintBatchSubmission, localIDs []int) ([]FingerprintRejection, error) {
	var rejections []FingerprintRejection
	var firstErr error

	for i, fp := range fingerprints {
		result, err := c.client.SubmitFingerprint(ctx, graphql.FingerprintSubmission{
			SceneID: fp.SceneID,
			Fingerprint: &graphql.FingerprintInput{
				Hash:      fp.Hash,
				Algorithm: fp.Algorithm,
				Duration:  fp.Duration,
			},
		})
		if err == nil {
			if !result.GetSubmitFingerprint() {
				return nil, errors.New("stash-box did not confirm fingerprint submission")
			}
			continue
		}

		gqlErrs, network := graphqlErrors(err)
		if network || len(gqlErrs) == 0 {
			return nil, err
		}
		if firstErr == nil {
			firstErr = err
		}
		// errors here can't be told apart from temporary failures, so keep them for retry
		rejections = append(rejections, FingerprintRejection{SceneID: localIDs[i], Error: gqlErrs[0].Message, Retry: true})
	}

	// every fingerprint failing points at the stash-box (e.g. not authorised), not the fingerprints
	if len(fingerprints) > 0 && len(rejections) == len(fingerprints) {
		return nil, firstErr
	}

	return rejections, nil
}

// graphqlErrors returns the GraphQL errors of a stash-box response error,
// and whether it was a network error.
func graphqlErrors(err error) (gqlerror.List, bool) {
	var errResp *clientv2.ErrorResponse
	if !errors.As(err, &errResp) || errResp.GqlErrors == nil {
		return nil, errResp != nil && errResp.NetworkError != nil
	}
	return *errResp.GqlErrors, errResp.NetworkError != nil
}

func appendFingerprintUnique(v []*graphql.FingerprintInput, toAdd *graphql.FingerprintInput) []*graphql.FingerprintInput {
	for _, vv := range v {
		if vv.Algorithm == toAdd.Algorithm && vv.Hash == toAdd.Hash {
			return v
		}
	}

	return append(v, toAdd)
}

func appendFingerprintsUnique(v []*graphql.FingerprintInput, toAdd ...*graphql.FingerprintInput) []*graphql.FingerprintInput {
	for _, a := range toAdd {
		v = appendFingerprintUnique(v, a)
	}

	return v
}
