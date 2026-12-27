package stashbox

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Yamashou/gqlgenc/clientv2"
)

// SceneUpdateInfo is when a scene was last changed on the stash-box.
type SceneUpdateInfo struct {
	Updated time.Time `json:"updated"`
	Deleted bool      `json:"deleted"`
}

const findSceneUpdateInfoQuery = `query FindSceneUpdateInfo ($id: ID!) {
	findScene(id: $id) {
		updated
		deleted
	}
}`

// FindSceneUpdateInfo returns when the scene was last changed, or nil if the
// stash-box doesn't have it. It asks for nothing else, so it's a small request.
func (c Client) FindSceneUpdateInfo(ctx context.Context, id string) (*SceneUpdateInfo, error) {
	var res struct {
		FindScene *SceneUpdateInfo `json:"findScene" graphql:"findScene"`
	}
	if err := c.client.Client.Post(ctx, "FindSceneUpdateInfo", findSceneUpdateInfoQuery, &res, map[string]interface{}{"id": id}); err != nil {
		return nil, readableError(err)
	}
	return res.FindScene, nil
}

// readableError returns what the stash-box says, instead of its whole answer.
func readableError(err error) error {
	var response *clientv2.ErrorResponse
	switch {
	case !errors.As(err, &response):
		return err
	case response.GqlErrors != nil && len(*response.GqlErrors) > 0:
		return errors.New((*response.GqlErrors)[0].Message)
	case response.NetworkError != nil:
		// the message is the body of the answer, which can be a whole page
		return fmt.Errorf("the stash-box answered with status %d", response.NetworkError.Code)
	default:
		return err
	}
}
