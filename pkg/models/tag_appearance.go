package models

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// TagObjectType is a type of object that a tag can be meant for.
type TagObjectType string

const (
	TagObjectTypeScene       TagObjectType = "SCENE"
	TagObjectTypeSceneMarker TagObjectType = "SCENE_MARKER"
	TagObjectTypeAudio       TagObjectType = "AUDIO"
	TagObjectTypeImage       TagObjectType = "IMAGE"
	TagObjectTypeGallery     TagObjectType = "GALLERY"
	TagObjectTypeGroup       TagObjectType = "GROUP"
	TagObjectTypePerformer   TagObjectType = "PERFORMER"
	TagObjectTypeStudio      TagObjectType = "STUDIO"
	TagObjectTypeStory       TagObjectType = "STORY"
)

var AllTagObjectType = []TagObjectType{
	TagObjectTypeScene,
	TagObjectTypeSceneMarker,
	TagObjectTypeAudio,
	TagObjectTypeImage,
	TagObjectTypeGallery,
	TagObjectTypeGroup,
	TagObjectTypePerformer,
	TagObjectTypeStudio,
	TagObjectTypeStory,
}

func (e TagObjectType) IsValid() bool {
	return slices.Contains(AllTagObjectType, e)
}

func (e TagObjectType) String() string {
	return string(e)
}

func (e *TagObjectType) UnmarshalGQL(v interface{}) error {
	str, ok := v.(string)
	if !ok {
		return fmt.Errorf("enums must be strings")
	}
	*e = TagObjectType(str)
	if !e.IsValid() {
		return fmt.Errorf("%s is not a valid TagObjectType", str)
	}
	return nil
}

func (e TagObjectType) MarshalGQL(w io.Writer) {
	fmt.Fprint(w, strconv.Quote(e.String()))
}

var tagColorRE = regexp.MustCompile("^#[0-9a-f]{6}$")

// NormalizeTagColor returns the color in lower case. It must be like #a1b2c3,
// or empty for no color.
func NormalizeTagColor(color string) (string, error) {
	color = strings.ToLower(strings.TrimSpace(color))
	if color != "" && !tagColorRE.MatchString(color) {
		return "", fmt.Errorf("%q is not a color like #a1b2c3", color)
	}
	return color, nil
}

type AppliesToLoader interface {
	GetAppliesTo(ctx context.Context, relatedID int) ([]TagObjectType, error)
}

func (s *Tag) LoadAppliesTo(ctx context.Context, l AppliesToLoader) error {
	return s.AppliesTo.load(func() ([]TagObjectType, error) {
		return l.GetAppliesTo(ctx, s.ID)
	})
}
