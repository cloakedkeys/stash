package models

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNormalizeImageKind(t *testing.T) {
	s := func(s string) *string { return &s }
	for _, tt := range []struct {
		in      *string
		want    *string
		wantErr bool
	}{
		{nil, nil, false},
		{s(""), nil, false},
		{s("   "), nil, false},
		{s("face"), s("face"), false},
		{s("  Full Body "), s("full body"), false},
		{s("wide_banner-2"), s("wide_banner-2"), false},
		{s("Visage"), s("visage"), false},
		{s("顔"), s("顔"), false},
		{s(strings.Repeat("a", 32)), s(strings.Repeat("a", 32)), false},
		{s(strings.Repeat("a", 33)), nil, true},
		{s("face!"), nil, true},
		{s("a/b"), nil, true},
		{s("tab\there"), nil, true},
	} {
		got, err := NormalizeImageKind(tt.in)
		assert.Equal(t, tt.want, got, "%v", tt.in)
		assert.Equal(t, tt.wantErr, err != nil, "%v", tt.in)
	}
}
