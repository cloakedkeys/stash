package api

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/stashapp/stash/pkg/models"
)

// Saving an empty value would be an internal error.
func TestOptionalBoolNull(t *testing.T) {
	translator := changesetTranslator{inputMap: map[string]interface{}{"organized": nil}}
	assert.Equal(t, models.OptionalBool{}, translator.optionalBool(nil, "organized"))

	no := false
	translator = changesetTranslator{inputMap: map[string]interface{}{"organized": false}}
	assert.Equal(t, models.NewOptionalBool(false), translator.optionalBool(&no, "organized"))
	assert.Equal(t, models.OptionalBool{}, translator.optionalBool(&no, "favorite"))
}
