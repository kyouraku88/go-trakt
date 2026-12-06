package trakt_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/kyouraku88/go-trakt/trakt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Shared helpers
// ---------------------------------------------------------------------------

// newTestClient starts an httptest.Server backed by mux and returns a Trakt client pointed at it
// (for both API and OAuth requests). The server is
// closed automatically when t ends.
func newTestClient(t *testing.T, mux *http.ServeMux, opts ...trakt.ClientOption) *trakt.Trakt {
	t.Helper()

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	opts = append([]trakt.ClientOption{
		trakt.WithBaseURL(srv.URL),
		trakt.WithAuthURL(srv.URL),
		trakt.WithClientID("test-client"),
	}, opts...)

	c, err := trakt.New(opts...)
	require.NoError(t, err)

	return c
}

// writeJSON encodes v as JSON and writes it with the given status code.
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writePage writes v as JSON with Trakt's pagination headers.
func writePage(w http.ResponseWriter, page, pageCount int, v any) {
	w.Header().Set("X-Pagination-Page", strconv.Itoa(page))
	w.Header().Set("X-Pagination-Page-Count", strconv.Itoa(pageCount))
	w.Header().Set("X-Pagination-Limit", "10")
	writeJSON(w, http.StatusOK, v)
}

// assertAuth verifies the API identification headers are present.
func assertAuth(t *testing.T, r *http.Request) {
	t.Helper()
	assert.Equal(t, "test-client", r.Header.Get("trakt-api-key"))
	assert.Equal(t, "2", r.Header.Get("trakt-api-version"))
}

// ---------------------------------------------------------------------------
// TestNew — client construction validation
// ---------------------------------------------------------------------------

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		opts    []trakt.ClientOption
		wantErr string
	}{
		{name: "missing client ID", opts: nil, wantErr: "client ID is required"},
		{name: "valid", opts: []trakt.ClientOption{trakt.WithClientID("id")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := trakt.New(tt.opts...)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			assert.NotNil(t, c.Movie)
			assert.NotNil(t, c.Auth)
		})
	}
}

func TestClient_SendsNoBearerByItself(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /movies/tron", func(w http.ResponseWriter, r *http.Request) {
		assertAuth(t, r)
		assert.Empty(t, r.Header.Get("Authorization"))
		writeJSON(w, http.StatusOK, trakt.Movie{Title: "TRON"})
	})

	_, err := newTestClient(t, mux).Movie.Get(t.Context(), "tron")
	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

func TestAPIError(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /movies/missing", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("GET /movies/teapot", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "short and stout", http.StatusTeapot)
	})

	c := newTestClient(t, mux)

	_, err := c.Movie.Get(t.Context(), "missing")

	var apiErr *trakt.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
	assert.Contains(t, err.Error(), "trakt: get movie missing: trakt: HTTP 404")

	_, err = c.Movie.Get(t.Context(), "teapot")
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "short and stout", apiErr.Message)
}

// ---------------------------------------------------------------------------
// Pagination
// ---------------------------------------------------------------------------

func TestWatchlist_ListWithPagination(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/watchlist/movies", func(w http.ResponseWriter, r *http.Request) {
		assertAuth(t, r)
		assert.Equal(t, "5", r.URL.Query().Get("limit"))

		switch r.URL.Query().Get("page") {
		case "1":
			writePage(w, 1, 2, []trakt.ListItem{{ID: 1, Type: trakt.MediaTypeMovie}, {ID: 2, Type: trakt.MediaTypeMovie}})
		case "2":
			writePage(w, 2, 2, []trakt.ListItem{{ID: 3, Type: trakt.MediaTypeMovie}})
		default:
			t.Errorf("unexpected page %q", r.URL.Query().Get("page"))
		}
	})

	c := newTestClient(t, mux)

	var ids []int

	for page, err := range c.Watchlist.ListWithPagination(t.Context(), trakt.MediaTypeMovies, trakt.WithLimit(5)) {
		require.NoError(t, err)

		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
	}

	assert.Equal(t, []int{1, 2, 3}, ids)
}

func TestPagination_StopsOnEmptyPage(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/favorites", func(w http.ResponseWriter, _ *http.Request) {
		// Placeholder totals: page count always claims more pages.
		if calls.Add(1) == 1 {
			writePage(w, 1, 99, []trakt.ListItem{{ID: 1}})
			return
		}

		writePage(w, 2, 99, []trakt.ListItem{})
	})

	c := newTestClient(t, mux)

	pages := 0

	for _, err := range c.Favorites.ListWithPagination(t.Context(), "") {
		require.NoError(t, err)

		pages++
	}

	assert.Equal(t, 2, pages)
}

func TestPagination_YieldsError(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /sync/history", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	c := newTestClient(t, mux)

	for _, err := range c.History.ListWithPagination(t.Context(), "") {
		require.Error(t, err)
		return
	}

	t.Fatal("expected one iteration")
}

// headerTransport stands in for what an application does in a wrapping transport: here it swaps
// the bearer token per request, as a refreshing token source would.
type headerTransport struct {
	next  http.RoundTripper
	token string
}

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+h.token)

	return h.next.RoundTrip(r)
}

func TestWithHTTPClient_TransportIsUsed(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /movies/tron", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer from-transport", r.Header.Get("Authorization"))
		writeJSON(w, http.StatusOK, trakt.Movie{Title: "TRON"})
	})

	c := newTestClient(t, mux, trakt.WithHTTPClient(&http.Client{
		Transport: headerTransport{next: http.DefaultTransport, token: "from-transport"},
	}))

	_, err := c.Movie.Get(t.Context(), "tron")
	require.NoError(t, err)
}

func TestClient_DoesNotRetry(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("GET /movies/tron", func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	})

	c := newTestClient(t, mux)

	_, err := c.Movie.Get(t.Context(), "tron")

	var apiErr *trakt.APIError

	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusTooManyRequests, apiErr.StatusCode)
	assert.Equal(t, int32(1), calls.Load())
}
