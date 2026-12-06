package trakt

import (
	"context"
	"fmt"
	"iter"
	"time"
)

// HistoryService provides methods for the /sync/history endpoints. All of them require an
// authenticated client.
type HistoryService service

// HistoryItem is a single watch of a movie or episode.
type HistoryItem struct {
	ID        int64     `json:"id"`
	WatchedAt time.Time `json:"watched_at"`
	Action    string    `json:"action"`
	Type      MediaType `json:"type"`

	Movie   *Movie   `json:"movie,omitempty"`
	Show    *Show    `json:"show,omitempty"`
	Episode *Episode `json:"episode,omitempty"`
}

// RemoveHistoryRequest is the request body for HistoryService.Remove. Besides media Items, single
// plays can be removed by their history IDs.
type RemoveHistoryRequest struct {
	Items

	IDs []int64 `json:"ids,omitempty"`
}

// List returns one page of the user's watch history, most recent first. itemType (movies,
// episodes) narrows the list; empty returns everything. Use WithPage and WithLimit to paginate.
func (s *HistoryService) List(ctx context.Context, itemType MediaType, opts ...RequestOption) (*Page[HistoryItem], error) {
	return getList[HistoryItem](ctx, s.client, typedPath("/sync/history", itemType), "list history", nil, opts)
}

// ListWithPagination iterates all pages of the user's watch history.
func (s *HistoryService) ListWithPagination(ctx context.Context, itemType MediaType, opts ...RequestOption) iter.Seq2[Page[HistoryItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[HistoryItem], error) {
		return s.List(ctx, itemType, opts...)
	}, opts...)
}

// Add marks items as watched. An item without a watched_at is watched "now".
func (s *HistoryService) Add(ctx context.Context, items Items) (*SyncResult, error) {
	return postItems(ctx, s.client, "/sync/history", "add to history", items)
}

// Remove removes all watches, scrobbles and check-ins of the given items, or single plays by ID.
func (s *HistoryService) Remove(ctx context.Context, body RemoveHistoryRequest) (*SyncResult, error) {
	resp, err := s.client.R().
		SetContext(ctx).
		SetResult(&SyncResult{}).
		SetBody(body).
		Post("/sync/history/remove")
	if err != nil {
		return nil, fmt.Errorf("trakt: remove from history: %w", err)
	}

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("trakt: remove from history: %w", err)
	}

	return ptrResult[SyncResult](resp)
}
