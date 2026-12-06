# go-trakt

A Go client library for the [Trakt](https://developer.trakt.tv/) REST API.

## Installation

```sh
go get github.com/kyouraku88/go-trakt
```

## Usage

```go
client, err := trakt.New(trakt.WithClientID("your-client-id"))
if err != nil {
    log.Fatal(err)
}

// Fetch a movie by Trakt ID, slug or IMDb ID
movie, err := client.Movie.Get(ctx, "tron-legacy-2010", trakt.WithExtended("full", "images"))

// Search
page, err := client.Search.Query(ctx, []trakt.MediaType{trakt.MediaTypeMovie, trakt.MediaTypeShow}, "tron")

// Watchlist
_, err = client.Watchlist.Add(ctx, trakt.Items{
    Movies: []trakt.MovieItem{{IDs: trakt.IDs{Trakt: 12601}}},
})
```

### Authentication

Public endpoints only need a client ID. User endpoints need an OAuth access token, which the library does not attach itself (see below).

```go
// Device flow
client, _ := trakt.New(trakt.WithClientID(id), trakt.WithClientSecret(secret))

code, _ := client.Auth.RequestDeviceCode(ctx)
fmt.Println("Visit", code.VerificationURL, "and enter", code.UserCode)

tok, err := client.Auth.WaitForDeviceToken(ctx, code)
```

The library does no token management. Auth calls (`Refresh`, `Exchange`, ...) return a `Token`; storing it, refreshing
it before expiry and after a `401`, and swapping it into requests is the application's job. Refresh tokens are single
use, so refreshes must be serialized. A wrapping transport passed to `WithHTTPClient` is the natural place:

```go
type authTransport struct{ next http.RoundTripper /* + your token store */ }

func (t authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
    r = r.Clone(r.Context())
    r.Header.Set("Authorization", "Bearer "+currentAccessToken())
    return t.next.RoundTrip(r)
}

client, err := trakt.New(trakt.WithClientID(id), trakt.WithHTTPClient(&http.Client{Transport: authTransport{http.DefaultTransport}}))
```

### Pagination

Paginated endpoints (watchlist, favorites, collection, history, user lists, search) expose two methods. Page
metadata comes from Trakt's `X-Pagination-*` headers.

```go
// Single page — explicit control
page, err := client.Watchlist.List(ctx, trakt.MediaTypeMovies, trakt.WithPage(2), trakt.WithLimit(50))

// All pages — automatic iteration via range-over-func (Go 1.23+)
for page, err := range client.Watchlist.ListWithPagination(ctx, "", trakt.WithLimit(100)) {
    if err != nil {
        break
    }
    for _, item := range page.Items { ... }
}
```

### Rate limits, retries, timeouts

The library does none of these. A `429` is returned as an `*APIError` with status 429; honoring `Retry-After`,
retrying, throttling and timeouts belong to the application. Pass them in through `WithHTTPClient` by wrapping the
`http.RoundTripper`, which sees every request.

### Error handling

HTTP errors are returned as `*trakt.APIError`, which carries the status code:

```go
var apiErr *trakt.APIError
if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
    // handle 404
}
```

## Dependencies

- [`github.com/go-resty/resty/v2`](https://github.com/go-resty/resty) — HTTP client

## API reference

Endpoints are derived from the [`trakt/trakt-api`](https://github.com/trakt/trakt-api) contracts
(`projects/api/src/contracts`) and the [developer docs](https://developer.trakt.tv/). A local checkout is kept in
`ref/trakt-api` (git-ignored, see `Justfile`: `just ref`).

## License

[MIT](LICENSE)
