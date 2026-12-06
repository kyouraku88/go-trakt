package trakt_test

import (
	"net/http"
	"testing"

	"github.com/kyouraku88/go-trakt/trakt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMovieService_Get(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /movies/tron-legacy-2010", func(w http.ResponseWriter, r *http.Request) {
		assertAuth(t, r)
		assert.Equal(t, "full,images", r.URL.Query().Get("extended"))
		writeJSON(w, http.StatusOK, map[string]any{
			"title":    "TRON: Legacy",
			"year":     2010,
			"ids":      map[string]any{"trakt": 12601, "slug": "tron-legacy-2010", "imdb": "tt1104001", "tmdb": 20526},
			"overview": "Sam Flynn...",
			"runtime":  125,
			"genres":   []string{"science-fiction"},
			"images":   map[string]any{"poster": []string{"media.trakt.tv/p.webp"}},
		})
	})

	c := newTestClient(t, mux)

	got, err := c.Movie.Get(t.Context(), "tron-legacy-2010", trakt.WithExtended("full", "images"))
	require.NoError(t, err)
	assert.Equal(t, "TRON: Legacy", got.Title)
	assert.Equal(t, 12601, got.IDs.Trakt)
	assert.Equal(t, "tt1104001", got.IDs.Imdb)
	require.NotNil(t, got.Year)
	assert.Equal(t, 2010, *got.Year)
	require.NotNil(t, got.Runtime)
	assert.Equal(t, 125, *got.Runtime)
	assert.Equal(t, []string{"science-fiction"}, got.Genres)
	require.NotNil(t, got.Images)
	assert.Equal(t, []string{"media.trakt.tv/p.webp"}, got.Images.Poster)
}

func TestShowService_Get(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /shows/1390", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"title": "Game of Thrones", "year": 2011,
			"ids":    map[string]any{"trakt": 1390, "slug": "game-of-thrones", "tvdb": 121361},
			"airs":   map[string]any{"day": "Sunday", "time": "21:00", "timezone": "America/New_York"},
			"status": "ended", "aired_episodes": 73, "first_aired": "2011-04-17T01:00:00.000Z",
		})
	})

	c := newTestClient(t, mux)

	got, err := c.Show.Get(t.Context(), "1390")
	require.NoError(t, err)
	assert.Equal(t, "Game of Thrones", got.Title)
	assert.Equal(t, 121361, got.IDs.Tvdb)
	require.NotNil(t, got.Airs)
	assert.Equal(t, "Sunday", *got.Airs.Day)
	require.NotNil(t, got.AiredEpisodes)
	assert.Equal(t, 73, *got.AiredEpisodes)
}

func TestSearchService_Query(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /search/movie,show", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "tron", r.URL.Query().Get("query"))
		assert.Equal(t, "20", r.URL.Query().Get("limit"))
		writePage(w, 1, 1, []map[string]any{
			{"type": "movie", "score": 1000.5, "movie": map[string]any{"title": "TRON", "ids": map[string]any{"trakt": 1}}},
			{"type": "show", "score": 10, "show": map[string]any{"title": "TRON: Uprising", "ids": map[string]any{"trakt": 2}}},
		})
	})

	c := newTestClient(t, mux)

	got, err := c.Search.Query(t.Context(), []trakt.MediaType{trakt.MediaTypeMovie, trakt.MediaTypeShow}, "tron", trakt.WithLimit(20))
	require.NoError(t, err)
	require.Len(t, got.Items, 2)
	require.NotNil(t, got.Items[0].Movie)
	assert.Equal(t, "TRON", got.Items[0].Movie.Title)
	require.NotNil(t, got.Items[1].Show)
	assert.Equal(t, trakt.MediaTypeShow, got.Items[1].Type)
}

func TestRecommendationService(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /recommendations/movies", func(w http.ResponseWriter, r *http.Request) {
		assertAuth(t, r)

		q := r.URL.Query()
		assert.Equal(t, "true", q.Get("ignore_collected"))
		assert.Equal(t, "false", q.Get("ignore_watchlisted"))
		assert.Equal(t, "100", q.Get("limit"))
		writeJSON(w, http.StatusOK, []map[string]any{{"title": "Heat", "ids": map[string]any{"trakt": 7}, "favorited_by": nil}})
	})
	mux.HandleFunc("DELETE /recommendations/movies/7", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /recommendations/shows/9", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	c := newTestClient(t, mux)

	got, err := c.Recommendation.ListMovies(t.Context(),
		trakt.WithIgnoreCollected(true), trakt.WithIgnoreWatchlisted(false), trakt.WithLimit(100))
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, 7, got[0].IDs.Trakt)

	require.NoError(t, c.Recommendation.HideMovie(t.Context(), "7"))

	var apiErr *trakt.APIError

	require.ErrorAs(t, c.Recommendation.HideShow(t.Context(), "9"), &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
}
