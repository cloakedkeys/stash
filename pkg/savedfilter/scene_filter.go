package savedfilter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/stashapp/stash/pkg/models"
)

// Saved filters have the format of the web interface: values have labels to
// show, and some of them are the text the user sees, such as 1080p. This
// converts them to what the server uses for filtering, in the same way as the
// interface does before it sends a filter.

type object = map[string]interface{}

var sceneResolutions = map[string]string{
	"144p": "VERY_LOW", "240p": "LOW", "360p": "R360P", "480p": "STANDARD",
	"540p": "WEB_HD", "720p": "STANDARD_HD", "1080p": "FULL_HD",
	"1440p": "QUAD_HD", "4k": "FOUR_K", "5k": "FIVE_K", "6k": "SIX_K",
	"7k": "SEVEN_K", "8k": "EIGHT_K", "Huge": "HUGE",
}

// the names of the languages of captions, with the ones from before they were
// corrected
var captionLanguages = map[string]string{
	"Deutsch": "de", "English": "en", "Español": "es", "Français": "fr",
	"Italiano": "it", "日本語": "ja", "한국어": "ko", "Nederlands": "nl",
	"Português": "pt", "Русский": "ru", "Unknown": "00",
	"Deutsche": "de", "日本": "ja", "한국인": "ko", "Holandés": "nl",
}

var savedTimeRegexp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([ T]\d{2}:\d{2})?$`)

// SceneFilter returns the filter for the server of a saved filter for scenes.
// It returns an error if the filter has something that it doesn't know, because
// without it, the filter would find other scenes.
func SceneFilter(saved map[string]interface{}) (*models.SceneFilterType, error) {
	converted, err := convertSaved(saved)
	if err != nil {
		return nil, err
	}

	data, err := json.Marshal(converted)
	if err != nil {
		return nil, err
	}

	ret := &models.SceneFilterType{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(ret); err != nil {
		return nil, err
	}
	if err := checkModifiers(reflect.ValueOf(ret)); err != nil {
		return nil, err
	}
	return ret, nil
}

func convertSaved(saved object) (object, error) {
	ret := object{}
	for key, v := range saved {
		if err := convertSavedField(ret, key, v); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return ret, nil
}

func convertSavedField(ret object, key string, v interface{}) error {
	switch key {
	case "ALL_OF":
		list, ok := v.([]interface{})
		if !ok {
			return errUnexpected(v)
		}
		all := make([]interface{}, len(list))
		for i, item := range list {
			o, ok := item.(object)
			if !ok {
				return errUnexpected(item)
			}
			sub, err := convertSaved(o)
			if err != nil {
				return err
			}
			all[i] = sub
		}
		ret[key] = all
		return nil
	case "custom_fields":
		ret[key] = v
		return nil
	}

	o, ok := v.(object)
	if !ok {
		return errUnexpected(v)
	}

	switch key {
	case "AND", "OR", "NOT":
		sub, err := convertSaved(o)
		if err != nil {
			return err
		}
		ret[key] = sub
		return nil
	case "folder":
		folder, err := convertCondition(key, o)
		if err != nil {
			return err
		}
		ret["files_filter"] = object{"parent_folder": folder}
		return nil
	}

	c, err := convertCondition(key, o)
	if err != nil {
		return err
	}
	ret[key] = c
	return nil
}

func errUnexpected(v interface{}) error {
	return fmt.Errorf("unexpected value %v", v)
}

// convertCondition converts a condition, which is saved as a value and a
// modifier such as INCLUDES.
func convertCondition(key string, saved object) (interface{}, error) {
	value, modifier := saved["value"], saved["modifier"]
	text, isText := value.(string)

	switch key {
	case "favorite", "organized", "performer_favorite", "interactive", "watch_later":
		return text == "true", nil
	case "has_markers", "is_missing":
		return text, nil
	case "resolution":
		r, ok := sceneResolutions[text]
		if !ok {
			return nil, errUnexpected(value)
		}
		return object{"value": r, "modifier": modifier}, nil
	case "orientation":
		list, ok := value.([]interface{})
		if !ok {
			return nil, errUnexpected(value)
		}
		ret := make([]string, len(list))
		for i, v := range list {
			ret[i] = strings.ToUpper(fmt.Sprint(v))
		}
		return object{"value": ret}, nil
	case "duplicated":
		if isText {
			// from before there were several kinds of duplicates
			return object{"phash": text == "true"}, nil
		}
		if _, ok := saved["value"]; !ok {
			// saved as the value itself, as the interface also reads it
			ret := object{}
			for k, v := range saved {
				if k != "modifier" {
					ret[k] = v
				}
			}
			return ret, nil
		}
		return value, nil
	case "captions":
		if code, ok := captionLanguages[text]; ok {
			text = code
		}
		return object{"value": text, "modifier": modifier}, nil
	case "stash_id_endpoint":
		if isText {
			return object{"endpoint": "", "stash_id": text, "modifier": modifier}, nil
		}
		o, ok := value.(object)
		if !ok {
			return nil, errUnexpected(value)
		}
		return object{"endpoint": o["endpoint"], "stash_id": o["stashID"], "modifier": modifier}, nil
	}

	if isText {
		switch key {
		case "date", "production_date", "created_at", "updated_at", "last_played_at":
			// from before there were ranges, with the second value beside it
			return convertRange(key, object{"value": text, "value2": saved["value2"]}, modifier)
		}
		return object{"value": text, "modifier": modifier}, nil
	}

	switch v := value.(type) {
	case []interface{}:
		ids, err := labeledIDs(v)
		if err != nil {
			return nil, err
		}
		return object{"value": ids, "modifier": modifier}, nil
	case object:
		if _, ok := v["items"]; ok {
			return convertLabeled(key, v, modifier)
		}
		return convertRange(key, v, modifier)
	case nil:
		return convertRange(key, object{}, modifier)
	default:
		// a number, from before there were ranges
		return convertRange(key, object{"value": v, "value2": saved["value2"]}, modifier)
	}
}

func labeledIDs(list []interface{}) ([]string, error) {
	ret := make([]string, len(list))
	for i, item := range list {
		o, ok := item.(object)
		if !ok || o["id"] == nil {
			return nil, errUnexpected(item)
		}
		ret[i] = fmt.Sprint(o["id"])
	}
	return ret, nil
}

// convertLabeled converts chosen objects, such as tags with their sub-tags.
func convertLabeled(key string, value object, modifier interface{}) (interface{}, error) {
	ret := object{"modifier": modifier}
	for from, to := range map[string]string{"items": "value", "excluded": "excludes"} {
		list, _ := value[from].([]interface{})
		ids, err := labeledIDs(list)
		if err != nil {
			return nil, err
		}
		ret[to] = ids
	}

	// performers have no levels
	if depth, ok := value["depth"]; ok && key != "performers" {
		if modifier == string(models.CriterionModifierEquals) {
			depth = 0
		}
		ret["depth"] = depth
	}
	return ret, nil
}

// convertRange converts numbers, dates and times.
func convertRange(key string, value object, modifier interface{}) (interface{}, error) {
	ret := object{"modifier": modifier}

	switch key {
	case "date", "production_date":
		ret["value"] = ""
	case "created_at", "updated_at", "last_played_at":
		ret["value"] = ""
		for _, k := range []string{"value", "value2"} {
			text, _ := value[k].(string)
			if text = strings.TrimSpace(text); text == "" {
				continue
			}
			if !savedTimeRegexp.MatchString(text) {
				return nil, errUnexpected(text)
			}
			ret[k] = strings.Replace(text, " ", "T", 1)
		}
		return ret, nil
	case "phash_distance":
		ret["distance"] = value["distance"]
	default:
		ret["value"] = 0
	}

	for _, k := range []string{"value", "value2"} {
		if v := value[k]; v != nil {
			ret[k] = v
		}
	}
	return ret, nil
}
