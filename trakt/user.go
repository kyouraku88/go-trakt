package trakt

import (
	"context"
	"iter"
	"strings"
	"time"
)

// UserService provides methods for the /users endpoints. userID is the user's slug, or "me" for the
// authenticated user. Private profiles require an authenticated client.
type UserService service

// WatchedSeason is a watched season of a show.
type WatchedSeason struct {
	Number   int              `json:"number"`
	Episodes []WatchedEpisode `json:"episodes"`
}

// WatchedEpisode is a watched episode within a WatchedSeason.
type WatchedEpisode struct {
	Number        int       `json:"number"`
	Plays         int       `json:"plays"`
	LastWatchedAt time.Time `json:"last_watched_at"`
}

// WatchedItem is a movie or show a user has watched. Exactly one of Movie and Show is set.
type WatchedItem struct {
	Plays         int        `json:"plays"`
	LastWatchedAt time.Time  `json:"last_watched_at"`
	LastUpdatedAt time.Time  `json:"last_updated_at"`
	ResetAt       *time.Time `json:"reset_at,omitempty"`

	Movie   *Movie          `json:"movie,omitempty"`
	Show    *Show           `json:"show,omitempty"`
	Seasons []WatchedSeason `json:"seasons,omitempty"`
}

// ListWatched returns one page of the movies or shows a user has watched, most recent first.
// itemType is movies or shows. Use WithExtended("noseasons") to leave out season details.
func (s *UserService) ListWatched(ctx context.Context, userID string, itemType MediaType, opts ...RequestOption) (*Page[WatchedItem], error) {
	return getList[WatchedItem](ctx, s.client, "/users/{id}/watched/{type}", "list watched "+string(itemType),
		map[string]string{"id": userID, "type": string(itemType)}, opts)
}

// ListWatchedWithPagination iterates all pages of a user's watched movies or shows.
func (s *UserService) ListWatchedWithPagination(ctx context.Context, userID string, itemType MediaType, opts ...RequestOption) iter.Seq2[Page[WatchedItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[WatchedItem], error) {
		return s.ListWatched(ctx, userID, itemType, opts...)
	}, opts...)
}

// ListCollection returns one page of a user's collection. itemType is movies or shows.
func (s *UserService) ListCollection(ctx context.Context, userID string, itemType MediaType, opts ...RequestOption) (*Page[CollectionItem], error) {
	return getList[CollectionItem](ctx, s.client, "/users/{id}/collection/{type}", "list collection "+string(itemType),
		map[string]string{"id": userID, "type": string(itemType)}, opts)
}

// ListCollectionWithPagination iterates all pages of a user's collection.
func (s *UserService) ListCollectionWithPagination(ctx context.Context, userID string, itemType MediaType, opts ...RequestOption) iter.Seq2[Page[CollectionItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[CollectionItem], error) {
		return s.ListCollection(ctx, userID, itemType, opts...)
	}, opts...)
}

// ListListItems returns one page of the items on a user's custom list. types (movie, show, season,
// episode) narrows the list; empty returns movies and shows together. listID is the list's Trakt
// ID or slug.
func (s *UserService) ListListItems(ctx context.Context, userID, listID string, types []MediaType, opts ...RequestOption) (*Page[ListItem], error) {
	joined := make([]string, len(types))
	for i, t := range types {
		joined[i] = string(t)
	}

	path := "/users/{id}/lists/{list_id}/items"
	if len(joined) > 0 {
		path += "/" + strings.Join(joined, ",")
	}

	return getList[ListItem](ctx, s.client, path, "list items of list "+listID,
		map[string]string{"id": userID, "list_id": listID}, opts)
}

// ListListItemsWithPagination iterates all pages of the items on a user's custom list.
func (s *UserService) ListListItemsWithPagination(ctx context.Context, userID, listID string, types []MediaType, opts ...RequestOption) iter.Seq2[Page[ListItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[ListItem], error) {
		return s.ListListItems(ctx, userID, listID, types, opts...)
	}, opts...)
}
