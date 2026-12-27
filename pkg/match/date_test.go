package match

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPathToDate(t *testing.T) {
	for name, want := range map[string]string{
		"2020-01-05 Title.mp4":                 "2020-01-05",
		"Studio.2020.01.05.Title.mp4":          "2020-01-05",
		"Title_2020_01_05.mp4":                 "2020-01-05",
		"Title [2020 01 05].mp4":               "2020-01-05",
		"20200105_Title.mp4":                   "2020-01-05",
		"VID_20200105_123456.mp4":              "2020-01-05",
		"2020-01-05 (2020.01.05).mp4":          "2020-01-05",
		"2020-02-29.mp4":                       "2020-02-29",
		"1080 2020-01-05.mp4":                  "2020-01-05",
		"date without an extension 1999-12-31": "1999-12-31",

		// could be read in several ways
		"05-01-2020 Title.mp4":         "",
		"20-01-05 Title.mp4":           "",
		"Title 01.05.2020.mp4":         "",
		"2020-01.mp4":                  "",
		"2020-01-05 to 2020-02-10.mp4": "",
		"2020-01.05 Title.mp4":         "",

		// other numbers
		"Title 1920x1080.mp4": "",
		"Title 19201080.mp4":  "",
		"Title 20201305.mp4":  "",
		"2021-02-29.mp4":      "",
		"120200105.mp4":       "",
		"20200105123456.mp4":  "",
		"0000-01-05.mp4":      "",
		"9999-01-05.mp4":      "",
		"Title.mp4":           "",
	} {
		got := PathToDate(filepath.Join("library 2001-01-01", name))
		if want == "" {
			assert.Nil(t, got, name)
		} else if assert.NotNil(t, got, name) {
			assert.Equal(t, want, got.String(), name)
		}
	}
}
