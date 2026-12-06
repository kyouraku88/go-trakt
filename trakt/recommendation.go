package trakt

import (
	"context"
	"fmt"
)

// RecommendationService provides methods for the /recommendations endpoints. All of them require
// an authenticated client.
type RecommendationService service

// ListMovies returns personalized movie recommendations. Trakt returns 10 by default and up to 100
// with WithLimit. WithIgnoreCollected, WithIgnoreWatchlisted and WithExtended apply.
func (s *RecommendationService) ListMovies(ctx context.Context, opts ...RequestOption) ([]Movie, error) {
	return listRecommendations[Movie](ctx, s, "/recommendations/movies", "movies", opts)
}

// ListShows returns personalized show recommendations. See ListMovies for the supported options.
func (s *RecommendationService) ListShows(ctx context.Context, opts ...RequestOption) ([]Show, error) {
	return listRecommendations[Show](ctx, s, "/recommendations/shows", "shows", opts)
}

func listRecommendations[T any](ctx context.Context, s *RecommendationService, path, kind string, opts []RequestOption) ([]T, error) {
	req := s.client.R().
		SetContext(ctx).
		SetResult(&[]T{})
	applyOptions(req, opts)

	resp, err := req.Get(path)
	if err != nil {
		return nil, fmt.Errorf("trakt: list %s recommendations: %w", kind, err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: list %s recommendations: %w", kind, err)
	}

	return derefResult[[]T](resp)
}

// HideMovie stops a movie from being recommended. id is the Trakt ID or slug.
func (s *RecommendationService) HideMovie(ctx context.Context, id string) error {
	return s.hide(ctx, "/recommendations/movies/{id}", "movie", id)
}

// HideShow stops a show from being recommended. id is the Trakt ID or slug.
func (s *RecommendationService) HideShow(ctx context.Context, id string) error {
	return s.hide(ctx, "/recommendations/shows/{id}", "show", id)
}

func (s *RecommendationService) hide(ctx context.Context, path, kind, id string) error {
	resp, err := s.client.R().
		SetContext(ctx).
		SetPathParam("id", id).
		Delete(path)
	if err != nil {
		return fmt.Errorf("trakt: hide %s recommendation %s: %w", kind, id, err)
	}

	if err := checkResponse(resp); err != nil {
		return fmt.Errorf("trakt: hide %s recommendation %s: %w", kind, id, err)
	}

	return nil
}
