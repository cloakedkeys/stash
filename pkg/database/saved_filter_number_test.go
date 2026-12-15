package database_test

import (
	"encoding/json"
	"testing"

	"github.com/stashapp/stash/pkg/database"
	"github.com/stretchr/testify/require"
)

func TestDecodeSavedFilterMapOutOfRangeNumbers(t *testing.T) {
	got, err := database.DecodeSavedFilterMap(`{"bad":1e400,"values":[0,{"nested":-1e400},2.5],"keep":"1e400"}`)
	require.NoError(t, err)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)
	require.JSONEq(t, `{"bad":null,"values":[0,{"nested":null},2.5],"keep":"1e400"}`, string(encoded))

	_, err = database.DecodeSavedFilterMap(`{}{}`)
	require.Error(t, err)
}
