package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetSorts(t *testing.T) {
	title, empty, desc := "title", "", SortDirectionEnumDesc
	for _, tt := range []struct {
		name    string
		filter  *FindFilterType
		want    []FindSort
		wantErr bool
	}{
		{"no filter", nil, nil, false},
		{"no sort", &FindFilterType{}, nil, false},
		{"empty sort", &FindFilterType{Sort: &empty}, nil, false},
		{"one sort, as before", &FindFilterType{Sort: &title, Direction: &desc}, []FindSort{{"title", &desc}}, false},
		{"several replace it", &FindFilterType{Sort: &title, Sorts: []FindSort{{"date", &desc}, {"random_1", nil}}}, []FindSort{{"date", &desc}, {"random_1", nil}}, false},
		{"too many", &FindFilterType{Sorts: []FindSort{{Sort: "a"}, {Sort: "b"}, {Sort: "c"}, {Sort: "d"}}}, nil, true},
		{"random first", &FindFilterType{Sorts: []FindSort{{Sort: "random_1"}, {Sort: "b"}}}, nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.filter.GetSorts()
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
	assert.Equal(t, "ASC", FindSort{}.GetDirection())
	assert.Equal(t, "DESC", FindSort{Direction: &desc}.GetDirection())
}

func TestGetSortsOr(t *testing.T) {
	title, empty, desc := "title", "", SortDirectionEnumDesc
	for _, tt := range []struct {
		name    string
		filter  *FindFilterType
		want    []FindSort
		wantErr bool
	}{
		{"no filter", nil, []FindSort{{"name", nil}}, false},
		{"no sort", &FindFilterType{Direction: &desc}, []FindSort{{"name", &desc}}, false},
		{"empty sort, rejected later", &FindFilterType{Sort: &empty}, []FindSort{{"", nil}}, false},
		{"one sort", &FindFilterType{Sort: &title}, []FindSort{{"title", nil}}, false},
		{"several", &FindFilterType{Sorts: []FindSort{{"date", &desc}, {"title", nil}}}, []FindSort{{"date", &desc}, {"title", nil}}, false},
		{"random first", &FindFilterType{Sorts: []FindSort{{Sort: "random_1"}, {Sort: "b"}}}, nil, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.filter.GetSortsOr("name")
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantErr, err != nil)
		})
	}
}
