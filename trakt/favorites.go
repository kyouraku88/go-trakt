package trakt

import (
	"context"
	"iter"
)

// FavoritesService provides methods for the /sync/favorites endpoints. All of them require an
// authenticated client. Favorites only hold movies and shows.
type FavoritesService service

// List returns one page of the user's favorites. itemType (movies, shows) narrows the list; empty
// returns both. Use WithPage and WithLimit to paginate.
func (s *FavoritesService) List(ctx context.Context, itemType MediaType, opts ...RequestOption) (*Page[ListItem], error) {
	return getList[ListItem](ctx, s.client, typedPath("/sync/favorites", itemType), "list favorites", nil, opts)
}

// ListWithPagination iterates all pages of the user's favorites.
func (s *FavoritesService) ListWithPagination(ctx context.Context, itemType MediaType, opts ...RequestOption) iter.Seq2[Page[ListItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[ListItem], error) {
		return s.List(ctx, itemType, opts...)
	}, opts...)
}

// Add adds movies or shows to favorites.
func (s *FavoritesService) Add(ctx context.Context, items Items) (*SyncResult, error) {
	return postItems(ctx, s.client, "/sync/favorites", "add to favorites", items)
}

// Remove removes movies or shows from favorites.
func (s *FavoritesService) Remove(ctx context.Context, items Items) (*SyncResult, error) {
	return postItems(ctx, s.client, "/sync/favorites/remove", "remove from favorites", items)
}
