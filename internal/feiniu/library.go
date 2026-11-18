package feiniu

import (
	"context"
	"net/url"
	"time"
)

type Playlist struct {
	GUID       string `json:"guid"`
	Name       string `json:"name"`
	TrackCount Number `json:"trackCount"`
}

type PlaylistPage struct {
	List  []Playlist `json:"list"`
	Total Number     `json:"total"`
}

func (c *Client) Playlists(ctx context.Context, page, size int) (PlaylistPage, error) {
	var result PlaylistPage
	err := c.request(ctx, "GET", "/playlist/list?"+pageParams(page, size).Encode(), nil, &result)
	return result, err
}

func (c *Client) PlaylistTracks(ctx context.Context, guid string, page, size int) (Page, error) {
	params := pageParams(page, size)
	params.Set("playlistGUID", guid)
	var result Page
	err := c.request(ctx, "GET", "/track/playlist-detail/list?"+params.Encode(), nil, &result)
	return result, err
}

func (c *Client) Favorites(ctx context.Context, page, size int) (Page, error) {
	var result Page
	err := c.request(ctx, "GET", "/favorite-track/list?"+pageParams(page, size).Encode(), nil, &result)
	for i := range result.List {
		result.List[i].Favorite = true
	}
	return result, err
}

func (c *Client) SetFavorite(ctx context.Context, guid string, favorite bool) error {
	path := "/favorite-track/delete"
	if favorite {
		path = "/favorite-track/create"
	}
	return c.request(ctx, "POST", path, map[string]string{"trackGUID": guid}, nil)
}

func (c *Client) PlayHistory(ctx context.Context, page, size int) (Page, error) {
	var result Page
	err := c.request(ctx, "GET", "/play-history/list?"+pageParams(page, size).Encode(), nil, &result)
	return result, err
}

func (c *Client) ReportPlayback(ctx context.Context, guid string, occurredAt time.Time) error {
	event := map[string]any{
		"eventType":  "track_play",
		"occurredAt": occurredAt.UnixMilli(),
		"payload":    map[string]string{"trackGUID": guid},
	}
	return c.request(ctx, "POST", "/event/report", map[string]any{"events": []any{event}}, nil)
}

func (c *Client) Lyrics(ctx context.Context, guid string) (string, error) {
	var result struct {
		Preferred string `json:"preferred"`
		List      []struct {
			GUID    string `json:"guid"`
			Content string `json:"content"`
		} `json:"list"`
	}
	err := c.request(ctx, "GET", "/lyric/list?"+url.Values{"trackGUID": {guid}}.Encode(), nil, &result)
	if err != nil || len(result.List) == 0 {
		return "", err
	}
	for _, item := range result.List {
		if item.GUID == result.Preferred && item.Content != "" {
			return item.Content, nil
		}
	}
	return result.List[0].Content, nil
}
