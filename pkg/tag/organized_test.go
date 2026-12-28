package tag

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
			var data jsonschema.Tag
			require.NoError(t, json.Unmarshal([]byte(input), &data))
			i := Importer{Input: data}
			ctx := context.Background()
			require.NoError(t, i.PreImport(ctx))
			require.Equal(t, input == `{"name":"New export","organized":true}`, i.tag.Organized)

			reader := mocks.NewDatabase().Tag
			reader.On("GetAliases", ctx, i.tag.ID).Return(nil, nil).Once()
			reader.On("GetStashIDs", ctx, i.tag.ID).Return(nil, nil).Once()
			reader.On("GetImage", ctx, i.tag.ID).Return(nil, nil).Once()
			reader.On("FindByChildTagID", ctx, i.tag.ID).Return(nil, nil).Once()
			reader.On("GetCustomFields", ctx, i.tag.ID).Return(nil, nil).Once()
			reader.On("GetAppliesTo", ctx, i.tag.ID).Return(nil, nil).Once()
			output, err := ToJSON(ctx, reader, &i.tag)
			require.NoError(t, err)
			require.Equal(t, i.tag.Organized, output.Organized)
			exported, err := json.Marshal(output)
			require.NoError(t, err)
			if i.tag.Organized {
				require.Contains(t, string(exported), `"organized":true`)
			} else {
				require.NotContains(t, string(exported), `"organized"`)
			}
		})
	}
}
