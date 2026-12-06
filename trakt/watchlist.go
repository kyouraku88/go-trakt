package trakt

import (
	"context"
	"iter"
)

// WatchlistService provides methods for the /sync/watchlist endpoints. All of them require an
// authenticated client.
type WatchlistService service

// List returns one page of the user's watchlist. itemType (movies, shows, seasons, episodes)
// narrows the list; empty returns movies and shows together. Use WithPage and WithLimit to paginate.
func (s *WatchlistService) List(ctx context.Context, itemType MediaType, opts ...RequestOption) (*Page[ListItem], error) {
	return getList[ListItem](ctx, s.client, typedPath("/sync/watchlist", itemType), "list watchlist", nil, opts)
}

// ListWithPagination iterates all pages of the user's watchlist.
func (s *WatchlistService) ListWithPagination(ctx context.Context, itemType MediaType, opts ...RequestOption) iter.Seq2[Page[ListItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[ListItem], error) {
		return s.List(ctx, itemType, opts...)
	}, opts...)
}

// Add adds movies, shows, seasons or episodes to the watchlist.
func (s *WatchlistService) Add(ctx context.Context, items Items) (*SyncResult, error) {
	return postItems(ctx, s.client, "/sync/watchlist", "add to watchlist", items)
}

// Remove removes movies, shows, seasons or episodes from the watchlist.
func (s *WatchlistService) Remove(ctx context.Context, items Items) (*SyncResult, error) {
	return postItems(ctx, s.client, "/sync/watchlist/remove", "remove from watchlist", items)
}
