package trakt

import (
	"context"
	"iter"
	"strings"
)

// SearchService provides methods for the /search endpoints.
type SearchService service

// SearchResult is a single search hit. Which of Movie, Show, Season or Episode is set matches Type.
type SearchResult struct {
	Type    MediaType `json:"type"`
	Score   float64   `json:"score"`
	Movie   *Movie    `json:"movie,omitempty"`
	Show    *Show     `json:"show,omitempty"`
	Episode *Episode  `json:"episode,omitempty"`
}

// Query searches text fields of the given media types (movie, show, episode) for query, ordered by
// relevance. Use WithPage and WithLimit to paginate.
func (s *SearchService) Query(ctx context.Context, types []MediaType, query string, opts ...RequestOption) (*Page[SearchResult], error) {
	joined := make([]string, len(types))
	for i, t := range types {
		joined[i] = string(t)
	}

	opts = append([]RequestOption{withQuery(query)}, opts...)

	return getList[SearchResult](ctx, s.client, "/search/"+strings.Join(joined, ","), "search", nil, opts)
}

// QueryWithPagination iterates all pages of a search.
func (s *SearchService) QueryWithPagination(ctx context.Context, types []MediaType, query string, opts ...RequestOption) iter.Seq2[Page[SearchResult], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[SearchResult], error) {
		return s.Query(ctx, types, query, opts...)
	}, opts...)
}
