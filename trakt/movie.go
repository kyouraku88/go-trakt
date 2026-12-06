package trakt

import (
	"context"
	"fmt"
)

// MovieService provides methods for the /movies endpoints.
type MovieService service

// Get returns a single movie. id is the Trakt ID, Trakt slug or IMDb ID. Use WithExtended for
// "full" details, "images" or "colors".
func (s *MovieService) Get(ctx context.Context, id string, opts ...RequestOption) (*Movie, error) {
	req := s.client.R().
		SetContext(ctx).
		SetResult(&Movie{}).
		SetPathParam("id", id)
	applyOptions(req, opts)

	resp, err := req.Get("/movies/{id}")
	if err != nil {
		return nil, fmt.Errorf("trakt: get movie %s: %w", id, err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: get movie %s: %w", id, err)
	}

	return ptrResult[Movie](resp)
}
