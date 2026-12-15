package database

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

type SavedFilterStore interface {
	models.SavedFilterReaderWriter
}

// DecodeSavedFilterMap reads a saved object filter or its UI options. Older
// filters can contain numbers outside float64's range. Decode numbers explicitly
// so only that value becomes null and the rest of the filter stays usable.
func DecodeSavedFilterMap(s string) (map[string]interface{}, error) {
	var ret map[string]interface{}
	if !json.Valid([]byte(s)) {
		return nil, errors.New("invalid saved filter JSON")
	}
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	if err := d.Decode(&ret); err != nil {
		return nil, err
	}
	for key, value := range ret {
		ret[key] = savedFilterValue(value)
	}
	return ret, nil
}

func savedFilterValue(v interface{}) interface{} {
	switch x := v.(type) {
	case json.Number:
		n, err := x.Float64()
		if err != nil {
			return nil
		}
		return n
	case map[string]interface{}:
		for key, value := range x {
			x[key] = savedFilterValue(value)
		}
	case []interface{}:
		for i, value := range x {
			x[i] = savedFilterValue(value)
		}
	}
	return v
}
