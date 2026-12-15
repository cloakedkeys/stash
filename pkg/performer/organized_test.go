package performer

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stashapp/stash/pkg/models/jsonschema"
	"github.com/stashapp/stash/pkg/models/mocks"
	"github.com/stretchr/testify/require"
)

func TestImportOrganized(t *testing.T) {
	for _, input := range []string{`{"name":"Old export"}`, `{"name":"New export","organized":false}`, `{"name":"New export","organized":true}`} {
		t.Run(input, func(t *testing.T) {
			var data jsonschema.Performer
			require.NoError(t, json.Unmarshal([]byte(input), &data))
			i := Importer{Input: data}
			ctx := context.Background()
			require.NoError(t, i.PreImport(ctx))
			require.Equal(t, input == `{"name":"New export","organized":true}`, i.performer.Organized)

			reader := mocks.NewDatabase().Performer
			reader.On("GetAliases", ctx, i.performer.ID).Return(nil, nil).Once()
			reader.On("GetURLs", ctx, i.performer.ID).Return(nil, nil).Once()
			reader.On("GetStashIDs", ctx, i.performer.ID).Return(nil, nil).Once()
			reader.On("GetCustomFields", ctx, i.performer.ID).Return(nil, nil).Once()
			reader.On("GetImage", ctx, i.performer.ID).Return(nil, nil).Once()
			reader.On("GetAlternateImages", ctx, i.performer.ID).Return(nil, nil).Once()
			output, err := ToJSON(ctx, reader, &i.performer)
			require.NoError(t, err)
			require.Equal(t, i.performer.Organized, output.Organized)
			exported, err := json.Marshal(output)
			require.NoError(t, err)
			if i.performer.Organized {
				require.Contains(t, string(exported), `"organized":true`)
			} else {
				require.NotContains(t, string(exported), `"organized"`)
			}
		})
	}
}
