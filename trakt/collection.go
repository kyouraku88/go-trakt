package trakt

import (
	"context"
	"iter"
	"time"
)

// CollectionService provides methods for the /sync/collection endpoints. All of them require an
// authenticated client.
type CollectionService service

// CollectionMetadata describes the media properties of a collected file.
type CollectionMetadata struct {
	MediaType     string `json:"media_type,omitempty"`
	Resolution    string `json:"resolution,omitempty"`
	HDR           string `json:"hdr,omitempty"`
	Audio         string `json:"audio,omitempty"`
	AudioChannels string `json:"audio_channels,omitempty"`
	ThreeD        bool   `json:"3d,omitzero"`
}

// CollectedEpisode is a collected episode within a CollectedSeason.
type CollectedEpisode struct {
	Number      int                 `json:"number"`
	CollectedAt time.Time           `json:"collected_at"`
	Metadata    *CollectionMetadata `json:"metadata,omitempty"`
}

// CollectedSeason is a collected season of a show.
type CollectedSeason struct {
	Number   int                `json:"number"`
	Episodes []CollectedEpisode `json:"episodes"`
}

// CollectionItem is an entry of a collection. Movies and episodes carry CollectedAt and UpdatedAt,
// shows carry LastCollectedAt, LastUpdatedAt and Seasons. Type is only set by endpoints that mix
// kinds; the kind is otherwise implied by which of Movie, Show or Episode is set.
type CollectionItem struct {
	Type MediaType `json:"type,omitempty"`

	CollectedAt     *time.Time `json:"collected_at,omitempty"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
	LastCollectedAt *time.Time `json:"last_collected_at,omitempty"`
	LastUpdatedAt   *time.Time `json:"last_updated_at,omitempty"`

	Movie    *Movie              `json:"movie,omitempty"`
	Show     *Show               `json:"show,omitempty"`
	Episode  *Episode            `json:"episode,omitempty"`
	Seasons  []CollectedSeason   `json:"seasons,omitempty"`
	Metadata *CollectionMetadata `json:"metadata,omitempty"`
}

// List returns one page of the user's collection. itemType is movies, shows or episodes.
// Use WithPage and WithLimit to paginate.
func (s *CollectionService) List(ctx context.Context, itemType MediaType, opts ...RequestOption) (*Page[CollectionItem], error) {
	return getList[CollectionItem](ctx, s.client, typedPath("/sync/collection", itemType), "list collection", nil, opts)
}

// ListWithPagination iterates all pages of the user's collection.
func (s *CollectionService) ListWithPagination(ctx context.Context, itemType MediaType, opts ...RequestOption) iter.Seq2[Page[CollectionItem], error] {
	return paginate(ctx, func(ctx context.Context, opts ...RequestOption) (*Page[CollectionItem], error) {
		return s.List(ctx, itemType, opts...)
	}, opts...)
}

// Remove removes movies, shows, seasons or episodes from the collection.
func (s *CollectionService) Remove(ctx context.Context, items Items) (*SyncResult, error) {
	return postItems(ctx, s.client, "/sync/collection/remove", "remove from collection", items)
}
