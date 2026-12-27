package match

import (
	"path/filepath"
	"regexp"
	"time"

	"github.com/stashapp/stash/pkg/models"
)

// dateRegexp finds dates with a four-digit year, in the order year, month and
// day. Other orders, or years with two digits, could be read in several ways.
var dateRegexp = regexp.MustCompile(`\d{4}(?:-\d{2}-|\.\d{2}\.|_\d{2}_| \d{2} |\d{2})\d{2}`)

const earliestYear = 1900

// PathToDate returns the date in the name of a file or folder. It returns nil if
// there's none, or if there are different ones.
func PathToDate(path string) *models.Date {
	name := filepath.Base(path)

	var found *models.Date
	for i := 0; i < len(name); {
		loc := dateRegexp.FindStringIndex(name[i:])
		if loc == nil {
			break
		}
		start, end := i+loc[0], i+loc[1]

		date := parseDate(name[start:end])
		// more digits next to it make it another number, such as an ID
		if date == nil || isDigitAt(name, start-1) || isDigitAt(name, end) {
			i = start + 1
			continue
		}

		if found != nil && *found != *date {
			return nil
		}
		found = date
		i = end
	}

	return found
}

func isDigitAt(s string, i int) bool {
	return i >= 0 && i < len(s) && s[i] >= '0' && s[i] <= '9'
}

func parseDate(s string) *models.Date {
	digits := make([]byte, 0, len("20060102"))
	for i := range len(s) {
		if isDigitAt(s, i) {
			digits = append(digits, s[i])
		}
	}

	// this also refuses days that don't exist
	t, err := time.Parse("20060102", string(digits))
	if err != nil || t.Year() < earliestYear || t.After(time.Now().AddDate(1, 0, 0)) {
		return nil
	}

	date, err := models.ParseDate(t.Format(time.DateOnly))
	if err != nil {
		return nil
	}
	return &date
}
