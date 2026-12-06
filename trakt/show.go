package trakt

import (
	"context"
	"fmt"
)

// ShowService provides methods for the /shows endpoints.
type ShowService service

// Get returns a single show. id is the Trakt ID, Trakt slug or IMDb ID. Use WithExtended for
// "full" details, "images" or "colors".
func (s *ShowService) Get(ctx context.Context, id string, opts ...RequestOption) (*Show, error) {
	req := s.client.R().
		SetContext(ctx).
		SetResult(&Show{}).
		SetPathParam("id", id)
	applyOptions(req, opts)

	resp, err := req.Get("/shows/{id}")
	if err != nil {
		return nil, fmt.Errorf("trakt: get show %s: %w", id, err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: get show %s: %w", id, err)
	}

	return ptrResult[Show](resp)
}
