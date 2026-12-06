package trakt_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kyouraku88/go-trakt/trakt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func movieItems(traktID int) trakt.Items {
	return trakt.Items{Movies: []trakt.MovieItem{{IDs: trakt.IDs{Trakt: traktID}}}}
}

func TestWatchlistService_ListMixed(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/watchlist", func(w http.ResponseWriter, r *http.Request) {
		assertAuth(t, r)
		writePage(w, 1, 1, []map[string]any{
			{"rank": 1, "id": 10, "listed_at": "2024-01-02T03:04:05.000Z", "type": "movie", "movie": map[string]any{"title": "A", "ids": map[string]any{"trakt": 1}}},
			{"rank": 2, "id": 11, "listed_at": "2024-01-02T03:04:05.000Z", "type": "show", "show": map[string]any{"title": "B", "ids": map[string]any{"trakt": 2}}},
		})
	})

	c := newTestClient(t, mux)

	got, err := c.Watchlist.List(t.Context(), "")
	require.NoError(t, err)
	require.Len(t, got.Items, 2)
	assert.Equal(t, 1, got.Page)
	assert.Equal(t, 1, got.PageCount)
	assert.Equal(t, trakt.MediaTypeMovie, got.Items[0].Type)
	assert.Equal(t, 1, got.Items[0].Movie.IDs.Trakt)
	assert.Nil(t, got.Items[0].Show)
	assert.Equal(t, 2, got.Items[1].Show.IDs.Trakt)
	assert.Equal(t, 2024, got.Items[0].ListedAt.Year())
}

func TestWatchlistService_AddRemove(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /sync/watchlist", func(w http.ResponseWriter, r *http.Request) {
		var body trakt.Items
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))

		if assert.Len(t, body.Movies, 1) {
			assert.Equal(t, 550, body.Movies[0].IDs.Trakt)
		}

		writeJSON(w, http.StatusCreated, map[string]any{
			"added": map[string]any{"movies": 1, "shows": 0}, "existing": map[string]any{"movies": 0},
			"not_found": map[string]any{"movies": []any{}}, "list": map[string]any{"updated_at": "2024-01-02T03:04:05.000Z", "item_count": 3},
		})
	})
	mux.HandleFunc("POST /sync/watchlist/remove", func(w http.ResponseWriter, r *http.Request) {
		raw := map[string]any{}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		assert.Equal(t, map[string]any{"shows": []any{map[string]any{"ids": map[string]any{"trakt": float64(9)}}}}, raw)
		writeJSON(w, http.StatusOK, map[string]any{
			"deleted":   map[string]any{"shows": 1},
			"not_found": map[string]any{"movies": []any{map[string]any{"ids": map[string]any{"trakt": 99}}}},
		})
	})

	c := newTestClient(t, mux)

	added, err := c.Watchlist.Add(t.Context(), movieItems(550))
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added.Movies)
	assert.Equal(t, 3, added.List.ItemCount)

	removed, err := c.Watchlist.Remove(t.Context(), trakt.Items{Shows: []trakt.ShowItem{{IDs: trakt.IDs{Trakt: 9}}}})
	require.NoError(t, err)
	assert.Equal(t, 1, removed.Deleted.Shows)
	require.Len(t, removed.NotFound.Movies, 1)
	assert.Equal(t, 99, removed.NotFound.Movies[0].IDs.Trakt)
}

func TestFavoritesService(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/favorites/shows", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []trakt.ListItem{{ID: 5, Type: trakt.MediaTypeShow}})
	})
	mux.HandleFunc("POST /sync/favorites", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusCreated, map[string]any{"added": map[string]any{"movies": 1}})
	})
	mux.HandleFunc("POST /sync/favorites/remove", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"deleted": map[string]any{"movies": 1}})
	})

	c := newTestClient(t, mux)

	got, err := c.Favorites.List(t.Context(), trakt.MediaTypeShows)
	require.NoError(t, err)
	require.Len(t, got.Items, 1)

	added, err := c.Favorites.Add(t.Context(), movieItems(1))
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added.Movies)

	removed, err := c.Favorites.Remove(t.Context(), movieItems(1))
	require.NoError(t, err)
	assert.Equal(t, 1, removed.Deleted.Movies)
}

func TestHistoryService(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/history/movies", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []map[string]any{{
			"id": 123456789012, "watched_at": "2024-01-02T03:04:05.000Z", "action": "watch", "type": "movie",
			"movie": map[string]any{"title": "A", "ids": map[string]any{"trakt": 1}},
		}})
	})
	mux.HandleFunc("POST /sync/history", func(w http.ResponseWriter, r *http.Request) {
		raw := map[string]any{}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		assert.JSONEq(t, `[{"ids":{"trakt":1},"watched_at":"now"}]`, string(mustMarshal(t, raw["movies"])))
		writeJSON(w, http.StatusCreated, map[string]any{"added": map[string]any{"movies": 1, "episodes": 0}})
	})
	mux.HandleFunc("POST /sync/history/remove", func(w http.ResponseWriter, r *http.Request) {
		raw := map[string]any{}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&raw))
		assert.Equal(t, []any{float64(42)}, raw["ids"])
		assert.Contains(t, raw, "movies")
		writeJSON(w, http.StatusOK, map[string]any{"deleted": map[string]any{"movies": 2}})
	})

	c := newTestClient(t, mux)

	list, err := c.History.List(t.Context(), trakt.MediaTypeMovies)
	require.NoError(t, err)
	assert.Equal(t, int64(123456789012), list.Items[0].ID)
	assert.Equal(t, "A", list.Items[0].Movie.Title)

	now := "now"
	added, err := c.History.Add(t.Context(), trakt.Items{Movies: []trakt.MovieItem{{IDs: trakt.IDs{Trakt: 1}, WatchedAt: &now}}})
	require.NoError(t, err)
	assert.Equal(t, 1, added.Added.Movies)

	removed, err := c.History.Remove(t.Context(), trakt.RemoveHistoryRequest{Items: movieItems(1), IDs: []int64{42}})
	require.NoError(t, err)
	assert.Equal(t, 2, removed.Deleted.Movies)
}

func TestCollectionService(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/collection/shows", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []map[string]any{{
			"last_collected_at": "2024-01-02T03:04:05.000Z",
			"show":              map[string]any{"title": "S", "ids": map[string]any{"trakt": 3}},
			"seasons":           []any{map[string]any{"number": 1, "episodes": []any{map[string]any{"number": 2, "collected_at": "2024-01-02T03:04:05.000Z"}}}},
		}})
	})
	mux.HandleFunc("POST /sync/collection/remove", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"deleted": map[string]any{"movies": 1, "episodes": 0}})
	})

	c := newTestClient(t, mux)

	got, err := c.Collection.List(t.Context(), trakt.MediaTypeShows)
	require.NoError(t, err)
	require.Len(t, got.Items, 1)
	require.NotNil(t, got.Items[0].LastCollectedAt)
	assert.Equal(t, 2, got.Items[0].Seasons[0].Episodes[0].Number)

	removed, err := c.Collection.Remove(t.Context(), movieItems(1))
	require.NoError(t, err)
	assert.Equal(t, 1, removed.Deleted.Movies)
}

func TestUserService(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/me/watched/movies", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []map[string]any{{
			"plays": 2, "last_watched_at": "2024-01-02T03:04:05.000Z", "last_updated_at": "2024-01-02T03:04:05.000Z",
			"movie": map[string]any{"title": "A", "year": 1999, "ids": map[string]any{"trakt": 1}},
		}})
	})
	mux.HandleFunc("GET /users/me/watched/shows", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "noseasons", r.URL.Query().Get("extended"))
		writePage(w, 1, 1, []map[string]any{{
			"plays": 5, "last_watched_at": "2024-01-02T03:04:05.000Z", "last_updated_at": "2024-01-02T03:04:05.000Z",
			"show": map[string]any{"title": "S", "ids": map[string]any{"trakt": 2}},
		}})
	})
	mux.HandleFunc("GET /users/bob/collection/movies", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []map[string]any{{
			"collected_at": "2024-01-02T03:04:05.000Z", "movie": map[string]any{"title": "A", "ids": map[string]any{"trakt": 1}},
			"metadata": map[string]any{"media_type": "bluray", "resolution": "uhd_4k", "3d": true},
		}})
	})
	mux.HandleFunc("GET /users/bob/lists/my-list/items/movie", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []trakt.ListItem{{ID: 1, Type: trakt.MediaTypeMovie, Movie: &trakt.Movie{Title: "A"}}})
	})
	mux.HandleFunc("GET /users/bob/lists/my-list/items", func(w http.ResponseWriter, _ *http.Request) {
		writePage(w, 1, 1, []trakt.ListItem{{ID: 1}, {ID: 2}})
	})

	c := newTestClient(t, mux)

	movies, err := c.User.ListWatched(t.Context(), "me", trakt.MediaTypeMovies)
	require.NoError(t, err)
	assert.Equal(t, 2, movies.Items[0].Plays)
	assert.Equal(t, 1, movies.Items[0].Movie.IDs.Trakt)

	shows, err := c.User.ListWatched(t.Context(), "me", trakt.MediaTypeShows, trakt.WithExtended("noseasons"))
	require.NoError(t, err)
	assert.Equal(t, 2, shows.Items[0].Show.IDs.Trakt)

	coll, err := c.User.ListCollection(t.Context(), "bob", trakt.MediaTypeMovies)
	require.NoError(t, err)
	assert.True(t, coll.Items[0].Metadata.ThreeD)
	assert.Equal(t, "uhd_4k", coll.Items[0].Metadata.Resolution)

	typed, err := c.User.ListListItems(t.Context(), "bob", "my-list", []trakt.MediaType{trakt.MediaTypeMovie})
	require.NoError(t, err)
	assert.Len(t, typed.Items, 1)

	all, err := c.User.ListListItems(t.Context(), "bob", "my-list", nil)
	require.NoError(t, err)
	assert.Len(t, all.Items, 2)
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()

	b, err := json.Marshal(v)
	assert.NoError(t, err)

	return b
}
