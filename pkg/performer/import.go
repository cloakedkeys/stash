package performer

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/sliceutil"
	"github.com/stashapp/stash/pkg/utils"
)

type ImporterReaderWriter interface {
	models.PerformerCreatorUpdater
	models.PerformerQueryer
	GetAlternateImages(ctx context.Context, performerID int) ([]models.PerformerImage, error)
	AddAlternateImage(ctx context.Context, performerID int, image []byte) (bool, error)
	RemoveAlternateImage(ctx context.Context, performerID int, checksum string) error
}

type Importer struct {
	ReaderWriter        ImporterReaderWriter
	TagWriter           models.TagFinderCreator
	Input               jsonschema.Performer
	MissingRefBehaviour models.ImportMissingRefEnum

	ID                 int
	performer          models.Performer
	customFields       models.CustomFieldMap
	imageData          []byte
	alternateImageData [][]byte
}

func (i *Importer) PreImport(_ context.Context) error {
	var err error
	i.performer, err = performerJSONToPerformer(i.Input)
	if err != nil {
		return err
	}
	i.customFields = i.Input.CustomFields

	if len(i.Input.Image) > 0 {
		i.imageData, err = utils.ProcessBase64ImageForImport(i.Input.Image)
		if err != nil {
			return fmt.Errorf("invalid image: %v", err)
		}
	}

	i.alternateImageData = nil
	for n, image := range i.Input.AlternateImages {
		data, err := utils.ProcessBase64ImageForImport(image)
		if err != nil {
			return fmt.Errorf("invalid alternate image %d: %w", n+1, err)
		}
		if data == nil {
			continue // skipped legacy text image
		}
		if len(data) == 0 {
			return fmt.Errorf("alternate image %d is empty", n+1)
		}
		i.alternateImageData = append(i.alternateImageData, data)
	}
	return nil
}

// Resolve tags only when writing a performer. Creating missing tags during
// PreImport would leave them behind when an existing performer is skipped.
func (i *Importer) populateTags(ctx context.Context) error {
	if len(i.Input.Tags) > 0 {

		tags, err := importTags(ctx, i.TagWriter, i.Input.Tags, i.MissingRefBehaviour)
		if err != nil {
			return err
		}

		for _, p := range tags {
			i.performer.TagIDs.Add(p.ID)
		}
	}

	return nil
}

func importTags(ctx context.Context, tagWriter models.TagFinderCreator, names []string, missingRefBehaviour models.ImportMissingRefEnum) ([]*models.Tag, error) {
	tags, err := tagWriter.FindByNames(ctx, names, false)
	if err != nil {
		return nil, err
	}

	var pluckedNames []string
	for _, tag := range tags {
		pluckedNames = append(pluckedNames, tag.Name)
	}

	missingTags := sliceutil.Filter(names, func(name string) bool {
		return !slices.Contains(pluckedNames, name)
	})

	if len(missingTags) > 0 {
		if missingRefBehaviour == models.ImportMissingRefEnumFail {
			return nil, fmt.Errorf("tags [%s] not found", strings.Join(missingTags, ", "))
		}

		if missingRefBehaviour == models.ImportMissingRefEnumCreate {
			createdTags, err := createTags(ctx, tagWriter, missingTags)
			if err != nil {
				return nil, fmt.Errorf("error creating tags: %v", err)
			}

			tags = append(tags, createdTags...)
		}

		// ignore if MissingRefBehaviour set to Ignore
	}

	return tags, nil
}

func createTags(ctx context.Context, tagWriter models.TagFinderCreator, names []string) ([]*models.Tag, error) {
	var ret []*models.Tag
	for _, name := range names {
		newTag := models.NewTag()
		newTag.Name = name

		err := tagWriter.Create(ctx, &models.CreateTagInput{
			Tag: &newTag,
		})
		if err != nil {
			return nil, err
		}

		ret = append(ret, &newTag)
	}

	return ret, nil
}

func (i *Importer) PostImport(ctx context.Context, id int) error {
	if len(i.imageData) > 0 {
		if err := i.ReaderWriter.UpdateImage(ctx, id, i.imageData); err != nil {
			return fmt.Errorf("error setting performer image: %v", err)
		}
	}

	// As with the primary image, an absent field leaves existing images alone.
	// An explicit list replaces the alternates when duplicate handling permits an update.
	if i.Input.AlternateImages != nil {
		images, err := i.ReaderWriter.GetAlternateImages(ctx, id)
		if err != nil {
			return err
		}
		for _, image := range images {
			if err := i.ReaderWriter.RemoveAlternateImage(ctx, id, image.Checksum); err != nil {
				return err
			}
		}
		for _, data := range i.alternateImageData {
			if _, err := i.ReaderWriter.AddAlternateImage(ctx, id, data); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *Importer) Name() string {
	return i.Input.Name
}

func (i *Importer) FindExistingID(ctx context.Context) (*int, error) {
	// use disambiguation as well
	performerFilter := models.PerformerFilterType{
		Name: &models.StringCriterionInput{
			Value:    i.Input.Name,
			Modifier: models.CriterionModifierEquals,
		},
	}

	if i.Input.Disambiguation != "" {
		performerFilter.Disambiguation = &models.StringCriterionInput{
			Value:    i.Input.Disambiguation,
			Modifier: models.CriterionModifierEquals,
		}
	}

	pp := 1
	findFilter := models.FindFilterType{
		PerPage: &pp,
	}

	existing, _, err := i.ReaderWriter.Query(ctx, &performerFilter, &findFilter)
	if err != nil {
		return nil, err
	}

	if len(existing) > 0 {
		id := existing[0].ID
		return &id, nil
	}

	return nil, nil
}

func (i *Importer) Create(ctx context.Context) (*int, error) {
	if err := i.populateTags(ctx); err != nil {
		return nil, err
	}

	err := i.ReaderWriter.Create(ctx, &models.CreatePerformerInput{
		Performer:    &i.performer,
		CustomFields: i.customFields,
	})
	if err != nil {
		return nil, fmt.Errorf("error creating performer: %v", err)
	}

	id := i.performer.ID
	return &id, nil
}

func (i *Importer) Update(ctx context.Context, id int) error {
	if err := i.populateTags(ctx); err != nil {
		return err
	}

	i.performer.ID = id
	err := i.ReaderWriter.Update(ctx, &models.UpdatePerformerInput{
		Performer: &i.performer,
		CustomFields: models.CustomFieldsInput{
			Full: i.customFields,
		},
	})
	if err != nil {
		return fmt.Errorf("error updating existing performer: %v", err)
	}

	return nil
}

func performerJSONToPerformer(performerJSON jsonschema.Performer) (models.Performer, error) {
	newPerformer := models.Performer{
		Name:           performerJSON.Name,
		Disambiguation: performerJSON.Disambiguation,
		Ethnicity:      performerJSON.Ethnicity,
		Country:        performerJSON.Country,
		EyeColor:       performerJSON.EyeColor,
		Measurements:   performerJSON.Measurements,
		FakeTits:       performerJSON.FakeTits,
		Tattoos:        performerJSON.Tattoos,
		Piercings:      performerJSON.Piercings,
		Aliases:        models.NewRelatedStrings(performerJSON.Aliases),
		Details:        performerJSON.Details,
		HairColor:      performerJSON.HairColor,
		Favorite:       performerJSON.Favorite,
		IgnoreAutoTag:  performerJSON.IgnoreAutoTag,
		CreatedAt:      performerJSON.CreatedAt.GetTime(),
		UpdatedAt:      performerJSON.UpdatedAt.GetTime(),

		TagIDs:   models.NewRelatedIDs([]int{}),
		StashIDs: models.NewRelatedStashIDs(performerJSON.StashIDs),
	}

	if len(performerJSON.URLs) > 0 {
		newPerformer.URLs = models.NewRelatedStrings(performerJSON.URLs)
	} else {
		urls := []string{}
		if performerJSON.URL != "" {
			urls = append(urls, performerJSON.URL)
		}
		if performerJSON.Twitter != "" {
			urls = append(urls, performerJSON.Twitter)
		}
		if performerJSON.Instagram != "" {
			urls = append(urls, performerJSON.Instagram)
		}

		if len(urls) > 0 {
			newPerformer.URLs = models.NewRelatedStrings(urls)
		}
	}

	if performerJSON.Gender != "" {
		v := models.GenderEnum(performerJSON.Gender)
		newPerformer.Gender = &v
	}

	if performerJSON.Circumcised != "" {
		v := models.CircumcisedEnum(performerJSON.Circumcised)
		newPerformer.Circumcised = &v
	}

	if performerJSON.Birthdate != "" {
		date, err := models.ParseDate(performerJSON.Birthdate)
		if err == nil {
			newPerformer.Birthdate = &date
		}
	}
	if performerJSON.Rating != 0 {
		newPerformer.Rating = &performerJSON.Rating
	}
	if performerJSON.DeathDate != "" {
		date, err := models.ParseDate(performerJSON.DeathDate)
		if err == nil {
			newPerformer.DeathDate = &date
		}
	}

	if performerJSON.Weight != 0 {
		newPerformer.Weight = &performerJSON.Weight
	}

	if performerJSON.PenisLength != 0 {
		newPerformer.PenisLength = &performerJSON.PenisLength
	}

	if performerJSON.Height != "" {
		h, err := strconv.Atoi(performerJSON.Height)
		if err == nil {
			newPerformer.Height = &h
		} else {
			logger.Warnf("error parsing height %q: %v", performerJSON.Height, err)
		}
	}

	// prefer explicit career_start/career_end, fall back to parsing legacy career_length
	if performerJSON.CareerStart != "" || performerJSON.CareerEnd != "" {
		careerStart, err := models.ParseDate(performerJSON.CareerStart)
		if err == nil {
			newPerformer.CareerStart = &careerStart
		}
		careerEnd, err := models.ParseDate(performerJSON.CareerEnd)
		if err == nil {
			newPerformer.CareerEnd = &careerEnd
		}
	} else if performerJSON.CareerLength != "" {
		start, end, err := models.ParseYearRangeString(performerJSON.CareerLength)
		if err != nil {
			return models.Performer{}, fmt.Errorf("invalid career_length %q: %w", performerJSON.CareerLength, err)
		}
		newPerformer.CareerStart = start
		newPerformer.CareerEnd = end
	}

	return newPerformer, nil
}
