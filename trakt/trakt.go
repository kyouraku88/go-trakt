// Package trakt provides a Go client for the Trakt REST API (https://developer.trakt.tv/).
package trakt

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
)

const (
	// DefaultBaseURL is the production Trakt API host.
	DefaultBaseURL = "https://api.trakt.tv"
	// DefaultAuthURL is the host Trakt requires for all OAuth requests.
	DefaultAuthURL = "https://auth.trakt.tv"

	apiVersion = "2"

	headerPaginationPage  = "X-Pagination-Page"
	headerPaginationCount = "X-Pagination-Page-Count"
	headerPaginationLimit = "X-Pagination-Limit"
	headerPaginationItems = "X-Pagination-Item-Count"

	defaultPaginationLimit = 10
)

// Trakt is the top-level client. Use New to construct one.
type Trakt struct {
	common service

	Auth           *AuthService
	Movie          *MovieService
	Show           *ShowService
	Search         *SearchService
	Recommendation *RecommendationService
	Watchlist      *WatchlistService
	Favorites      *FavoritesService
	Collection     *CollectionService
	History        *HistoryService
	User           *UserService
}

type service struct {
	client       *resty.Client
	authURL      string
	clientID     string
	clientSecret string
}

// ClientOption configures the client during construction.
type ClientOption func(*clientConfig) error

type clientConfig struct {
	baseURL      string
	authURL      string
	clientID     string
	clientSecret string
	httpClient   *http.Client
}

// WithBaseURL overrides the API host. Defaults to DefaultBaseURL.
func WithBaseURL(baseURL string) ClientOption {
	return func(c *clientConfig) error {
		c.baseURL = strings.TrimRight(baseURL, "/")
		return nil
	}
}

// WithAuthURL overrides the host used for OAuth requests. Defaults to DefaultAuthURL.
func WithAuthURL(authURL string) ClientOption {
	return func(c *clientConfig) error {
		c.authURL = strings.TrimRight(authURL, "/")
		return nil
	}
}

// WithClientID sets the application's client ID, sent as the trakt-api-key header. Required.
func WithClientID(id string) ClientOption {
	return func(c *clientConfig) error {
		c.clientID = id
		return nil
	}
}

// WithClientSecret sets the application's client secret, used by the OAuth endpoints.
// Trakt deprecates the secret in favor of PKCE; only set it from your own server.
func WithClientSecret(secret string) ClientOption {
	return func(c *clientConfig) error {
		c.clientSecret = secret
		return nil
	}
}

// WithHTTPClient replaces the default HTTP client transport. Everything that is not the API itself
// belongs here, in a wrapping http.RoundTripper: the OAuth bearer token (skip /oauth/ requests),
// token refresh, retries, rate limiting, timeouts, User-Agent.
func WithHTTPClient(hc *http.Client) ClientOption {
	return func(c *clientConfig) error {
		c.httpClient = hc
		return nil
	}
}

// New creates a new Trakt client. WithClientID is required.
func New(opts ...ClientOption) (*Trakt, error) {
	cfg := &clientConfig{
		baseURL: DefaultBaseURL,
		authURL: DefaultAuthURL,
	}
	for _, o := range opts {
		if err := o(cfg); err != nil {
			return nil, err
		}
	}

	if cfg.clientID == "" {
		return nil, errors.New("trakt: client ID is required")
	}

	rc := resty.New().
		SetBaseURL(cfg.baseURL).
		SetHeaders(map[string]string{
			"trakt-api-version": apiVersion,
			"trakt-api-key":     cfg.clientID,
			"Content-Type":      "application/json",
			"Accept":            "application/json",
		})
	if cfg.httpClient != nil {
		rc.SetTransport(cfg.httpClient.Transport)
	}

	t := &Trakt{}
	t.common.client = rc
	t.common.authURL = cfg.authURL
	t.common.clientID = cfg.clientID
	t.common.clientSecret = cfg.clientSecret
	t.Auth = (*AuthService)(&t.common)
	t.Movie = (*MovieService)(&t.common)
	t.Show = (*ShowService)(&t.common)
	t.Search = (*SearchService)(&t.common)
	t.Recommendation = (*RecommendationService)(&t.common)
	t.Watchlist = (*WatchlistService)(&t.common)
	t.Favorites = (*FavoritesService)(&t.common)
	t.Collection = (*CollectionService)(&t.common)
	t.History = (*HistoryService)(&t.common)
	t.User = (*UserService)(&t.common)

	return t, nil
}

// ---------------------------------------------------------------------------
// Request options
// ---------------------------------------------------------------------------

// RequestOption customizes the query parameters of a request. Shared by every endpoint that
// accepts the parameter.
type RequestOption func(*resty.Request)

// WithExtended requests extended info levels (e.g. "full", "images", "full,images"). Which levels
// an endpoint supports is documented per endpoint.
func WithExtended(levels ...string) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("extended", strings.Join(levels, ","))
	}
}

// WithPage sets the page number of a paginated request.
func WithPage(page int) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("page", strconv.Itoa(page))
	}
}

// WithLimit sets the page size of a paginated request. Endpoints cap this at their own maximum.
func WithLimit(limit int) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("limit", strconv.Itoa(limit))
	}
}

// WithIgnoreCollected excludes items already in the user's collection.
func WithIgnoreCollected(v bool) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("ignore_collected", strconv.FormatBool(v))
	}
}

// WithIgnoreWatchlisted excludes items already on the user's watchlist.
func WithIgnoreWatchlisted(v bool) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("ignore_watchlisted", strconv.FormatBool(v))
	}
}

// WithIgnoreWatched excludes items the user has already watched.
func WithIgnoreWatched(v bool) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("ignore_watched", strconv.FormatBool(v))
	}
}

func applyOptions(req *resty.Request, opts []RequestOption) {
	for _, o := range opts {
		o(req)
	}
}

// ---------------------------------------------------------------------------
// Shared DTOs
// ---------------------------------------------------------------------------

// MediaType is the kind of item an endpoint is scoped to.
type MediaType string

// MediaType values accepted in `{type}` path segments. Endpoints differ in whether they take the
// singular ("movie") or plural ("movies") form, so each service documents which constants it takes.
const (
	MediaTypeMovie   MediaType = "movie"
	MediaTypeShow    MediaType = "show"
	MediaTypeSeason  MediaType = "season"
	MediaTypeEpisode MediaType = "episode"

	MediaTypeMovies   MediaType = "movies"
	MediaTypeShows    MediaType = "shows"
	MediaTypeSeasons  MediaType = "seasons"
	MediaTypeEpisodes MediaType = "episodes"
)

// IDs are the identifiers of a movie, show, season or episode. Zero values mean "absent".
// Which fields Trakt returns depends on the item kind; when used in a request body at least one
// must be set.
type IDs struct {
	Trakt int      `json:"trakt,omitzero"`
	Slug  string   `json:"slug,omitempty"`
	Imdb  string   `json:"imdb,omitempty"`
	Tmdb  int      `json:"tmdb,omitzero"`
	Tvdb  int      `json:"tvdb,omitzero"`
	Plex  *PlexIDs `json:"plex,omitempty"`
}

// PlexIDs are the Plex identifiers returned with the "streaming_ids" extended level.
type PlexIDs struct {
	GUID *string `json:"guid,omitempty"`
	Slug *string `json:"slug,omitempty"`
}

// Images holds remote image URLs, returned with the "images" extended level. URLs carry no scheme.
type Images struct {
	Fanart   []string `json:"fanart,omitempty"`
	Poster   []string `json:"poster,omitempty"`
	Logo     []string `json:"logo,omitempty"`
	Clearart []string `json:"clearart,omitempty"`
	Banner   []string `json:"banner,omitempty"`
	Thumb    []string `json:"thumb,omitempty"`
}

// Colors holds dominant image colors, returned with the "colors" extended level.
type Colors struct {
	Poster []string `json:"poster,omitempty"`
}

// SocialIDs holds social media identifiers, returned with the "full" extended level.
type SocialIDs struct {
	Twitter   *string `json:"twitter,omitempty"`
	Facebook  *string `json:"facebook,omitempty"`
	Instagram *string `json:"instagram,omitempty"`
	Wikipedia *string `json:"wikipedia,omitempty"`
}

// Movie is a Trakt movie. Everything but Title and IDs is only populated with the extended level
// noted in the Trakt API docs (mostly "full").
type Movie struct {
	Title string `json:"title"`
	Year  *int   `json:"year,omitempty"`
	IDs   IDs    `json:"ids"`

	Images *Images `json:"images,omitempty"` // extended=images
	Colors *Colors `json:"colors,omitempty"` // extended=colors

	Tagline               *string    `json:"tagline,omitempty"`
	Overview              *string    `json:"overview,omitempty"`
	Released              *string    `json:"released,omitempty"`
	Runtime               *int       `json:"runtime,omitempty"`
	Country               *string    `json:"country,omitempty"`
	Status                *string    `json:"status,omitempty"`
	Rating                *float64   `json:"rating,omitempty"`
	Votes                 *int       `json:"votes,omitempty"`
	CommentCount          *int       `json:"comment_count,omitempty"`
	Trailer               *string    `json:"trailer,omitempty"`
	Homepage              *string    `json:"homepage,omitempty"`
	UpdatedAt             *time.Time `json:"updated_at,omitempty"`
	Language              *string    `json:"language,omitempty"`
	Languages             []string   `json:"languages,omitempty"`
	AvailableTranslations []string   `json:"available_translations,omitempty"`
	Genres                []string   `json:"genres,omitempty"`
	Subgenres             []string   `json:"subgenres,omitempty"`
	Certification         *string    `json:"certification,omitempty"`
	OriginalTitle         *string    `json:"original_title,omitempty"`
	AfterCredits          *bool      `json:"after_credits,omitempty"`
	DuringCredits         *bool      `json:"during_credits,omitempty"`
	SocialIDs             *SocialIDs `json:"social_ids,omitempty"`
}

// ShowAirs describes a show's regular broadcast schedule.
type ShowAirs struct {
	Day      *string `json:"day,omitempty"`
	Time     *string `json:"time,omitempty"`
	Timezone *string `json:"timezone,omitempty"`
}

// Show is a Trakt show. Everything but Title and IDs is only populated with the extended level
// noted in the Trakt API docs (mostly "full").
type Show struct {
	Title string `json:"title"`
	Year  *int   `json:"year,omitempty"`
	IDs   IDs    `json:"ids"`

	Images *Images `json:"images,omitempty"` // extended=images
	Colors *Colors `json:"colors,omitempty"` // extended=colors

	AiredEpisodes         *int       `json:"aired_episodes,omitempty"`
	Tagline               *string    `json:"tagline,omitempty"`
	Overview              *string    `json:"overview,omitempty"`
	FirstAired            *string    `json:"first_aired,omitempty"`
	LastAired             *string    `json:"last_aired,omitempty"`
	Airs                  *ShowAirs  `json:"airs,omitempty"`
	Runtime               *int       `json:"runtime,omitempty"`
	TotalRuntime          *int       `json:"total_runtime,omitempty"`
	Certification         *string    `json:"certification,omitempty"`
	Network               *string    `json:"network,omitempty"`
	Country               *string    `json:"country,omitempty"`
	Status                *string    `json:"status,omitempty"`
	Ending                *string    `json:"ending,omitempty"`
	Rating                *float64   `json:"rating,omitempty"`
	Votes                 *int       `json:"votes,omitempty"`
	CommentCount          *int       `json:"comment_count,omitempty"`
	Trailer               *string    `json:"trailer,omitempty"`
	Homepage              *string    `json:"homepage,omitempty"`
	UpdatedAt             *time.Time `json:"updated_at,omitempty"`
	Language              *string    `json:"language,omitempty"`
	Languages             []string   `json:"languages,omitempty"`
	AvailableTranslations []string   `json:"available_translations,omitempty"`
	Genres                []string   `json:"genres,omitempty"`
	Subgenres             []string   `json:"subgenres,omitempty"`
	OriginalTitle         *string    `json:"original_title,omitempty"`
	SocialIDs             *SocialIDs `json:"social_ids,omitempty"`
}

// Season is a season of a show.
type Season struct {
	Number   int       `json:"number"`
	IDs      IDs       `json:"ids,omitzero"`
	Episodes []Episode `json:"episodes,omitempty"`
}

// Episode is an episode of a show.
type Episode struct {
	Season      int        `json:"season,omitzero"`
	Number      int        `json:"number"`
	Title       *string    `json:"title,omitempty"`
	IDs         IDs        `json:"ids,omitzero"`
	FirstAired  *string    `json:"first_aired,omitempty"`
	Overview    *string    `json:"overview,omitempty"`
	Runtime     *int       `json:"runtime,omitempty"`
	CollectedAt *time.Time `json:"collected_at,omitempty"`
}

// ---------------------------------------------------------------------------
// Sync request / response bodies (watchlist, favorites, collection, history)
// ---------------------------------------------------------------------------

// MovieItem identifies a movie in a request body. Set IDs (or Title and Year).
type MovieItem struct {
	IDs   IDs     `json:"ids,omitzero"`
	Title *string `json:"title,omitempty"`
	Year  *int    `json:"year,omitempty"`

	Notes     *string `json:"notes,omitempty"`      // watchlist, favorites, lists (VIP only)
	WatchedAt *string `json:"watched_at,omitempty"` // history: UTC datetime, "released", "unknown" or "now"
}

// ShowItem identifies a show, and optionally some of its seasons, in a request body.
type ShowItem struct {
	IDs     IDs          `json:"ids,omitzero"`
	Title   *string      `json:"title,omitempty"`
	Year    *int         `json:"year,omitempty"`
	Seasons []SeasonItem `json:"seasons,omitempty"`

	Notes     *string `json:"notes,omitempty"`
	WatchedAt *string `json:"watched_at,omitempty"`
}

// SeasonItem identifies a season in a request body, either by number under a ShowItem or by IDs.
type SeasonItem struct {
	Number   int           `json:"number,omitzero"`
	IDs      IDs           `json:"ids,omitzero"`
	Episodes []EpisodeItem `json:"episodes,omitempty"`

	Notes     *string `json:"notes,omitempty"`
	WatchedAt *string `json:"watched_at,omitempty"`
}

// EpisodeItem identifies an episode in a request body, either by number under a SeasonItem or by IDs.
type EpisodeItem struct {
	Number int `json:"number,omitzero"`
	IDs    IDs `json:"ids,omitzero"`

	Notes     *string `json:"notes,omitempty"`
	WatchedAt *string `json:"watched_at,omitempty"`
}

// Items is the request body shared by the sync add/remove endpoints. It is also echoed back as the
// "not_found" part of their responses.
type Items struct {
	Movies   []MovieItem   `json:"movies,omitempty"`
	Shows    []ShowItem    `json:"shows,omitempty"`
	Seasons  []SeasonItem  `json:"seasons,omitempty"`
	Episodes []EpisodeItem `json:"episodes,omitempty"`
}

// Counts holds how many items of each kind a sync operation touched.
type Counts struct {
	Movies   int `json:"movies,omitzero"`
	Shows    int `json:"shows,omitzero"`
	Seasons  int `json:"seasons,omitzero"`
	Episodes int `json:"episodes,omitzero"`
}

// ListSummary describes the list after a change.
type ListSummary struct {
	UpdatedAt time.Time `json:"updated_at"`
	ItemCount int       `json:"item_count"`
}

// SyncResult is the response of the sync add/remove endpoints. Which count fields are set depends
// on the endpoint: Added/Existing on adds, Deleted on removes, Updated on history and collection.
type SyncResult struct {
	Added    *Counts      `json:"added,omitempty"`
	Updated  *Counts      `json:"updated,omitempty"`
	Existing *Counts      `json:"existing,omitempty"`
	Deleted  *Counts      `json:"deleted,omitempty"`
	NotFound *Items       `json:"not_found,omitempty"`
	List     *ListSummary `json:"list,omitempty"`
}

// ListItem is an entry of a watchlist, favorites or custom list. Exactly one of Movie, Show,
// Season or Episode is set, matching Type.
type ListItem struct {
	Rank     int       `json:"rank"`
	ID       int       `json:"id"`
	ListedAt time.Time `json:"listed_at"`
	Notes    *string   `json:"notes,omitempty"`
	Type     MediaType `json:"type"`

	Movie   *Movie   `json:"movie,omitempty"`
	Show    *Show    `json:"show,omitempty"`
	Season  *Season  `json:"season,omitempty"`
	Episode *Episode `json:"episode,omitempty"`
}

// ---------------------------------------------------------------------------
// Pagination
// ---------------------------------------------------------------------------

// Page is one page of a paginated endpoint, with the metadata Trakt reports in the
// X-Pagination-* response headers. Endpoints that are not paginated report a single page.
type Page[T any] struct {
	Items     []T
	Page      int
	PageCount int
	Limit     int
	ItemCount int
}

// paginate drives automatic pagination by repeatedly calling getPage with an injected page option
// and yielding each page via iter.Seq2. It stops after the last reported page or on an empty page
// (some endpoints report placeholder totals and must be walked until they run dry).
func paginate[T any, O ~func(*resty.Request)](
	ctx context.Context,
	getPage func(context.Context, ...O) (*Page[T], error),
	opts ...O,
) iter.Seq2[Page[T], error] {
	return func(yield func(Page[T], error) bool) {
		pageNumber := 1

		for {
			n := pageNumber
			pageOpt := O(func(r *resty.Request) {
				r.SetQueryParam("page", strconv.Itoa(n))
			})

			page, err := getPage(ctx, append(slices.Clone(opts), pageOpt)...)
			if err != nil {
				yield(Page[T]{}, err)
				return
			}

			if !yield(*page, nil) {
				return
			}

			if len(page.Items) == 0 || page.Page >= page.PageCount {
				return
			}

			pageNumber = page.Page + 1
		}
	}
}

// pageOf builds a Page from a decoded body and the pagination headers of resp.
func pageOf[T any](resp *resty.Response, items []T) *Page[T] {
	return &Page[T]{
		Items:     items,
		Page:      intHeader(resp, headerPaginationPage, 1),
		PageCount: intHeader(resp, headerPaginationCount, 1),
		Limit:     intHeader(resp, headerPaginationLimit, defaultPaginationLimit),
		ItemCount: intHeader(resp, headerPaginationItems, len(items)),
	}
}

// intHeader reads an integer response header, returning def when absent or malformed.
func intHeader(resp *resty.Response, name string, def int) int {
	v, err := strconv.Atoi(resp.Header().Get(name))
	if err != nil {
		return def
	}

	return v
}

// ---------------------------------------------------------------------------
// Response helpers
// ---------------------------------------------------------------------------

// derefResult extracts and dereferences a typed value from a resty response.
func derefResult[T any](resp *resty.Response) (T, error) {
	v, ok := resp.Result().(*T)
	if !ok {
		var zero T

		return zero, errors.New("trakt: unexpected response type")
	}

	return *v, nil
}

// ptrResult extracts a typed pointer from a resty response.
func ptrResult[T any](resp *resty.Response) (*T, error) {
	v, ok := resp.Result().(*T)
	if !ok {
		return nil, errors.New("trakt: unexpected response type")
	}

	return v, nil
}

// getList fetches a JSON array endpoint and wraps it, with its pagination headers, in a Page.
// op names the operation in error messages ("list watchlist").
func getList[T any](ctx context.Context, c *resty.Client, path, op string, pathParams map[string]string, opts []RequestOption) (*Page[T], error) {
	req := c.R().
		SetContext(ctx).
		SetResult(&[]T{}).
		SetPathParams(pathParams)
	applyOptions(req, opts)

	resp, err := req.Get(path)
	if err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	items, err := derefResult[[]T](resp)
	if err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	return pageOf(resp, items), nil
}

// postItems posts an Items body and decodes the SyncResult. op names the operation in errors.
func postItems(ctx context.Context, c *resty.Client, path, op string, body Items) (*SyncResult, error) {
	resp, err := c.R().
		SetContext(ctx).
		SetResult(&SyncResult{}).
		SetBody(body).
		Post(path)
	if err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: %s: %w", op, err)
	}

	return ptrResult[SyncResult](resp)
}

// typedPath appends "/{itemType}" to path, or returns path unchanged for an empty itemType.
func typedPath(path string, itemType MediaType) string {
	if itemType == "" {
		return path
	}

	return path + "/" + string(itemType)
}

// withQuery sets the "query" parameter of a search.
func withQuery(q string) RequestOption {
	return func(r *resty.Request) {
		r.SetQueryParam("query", q)
	}
}
