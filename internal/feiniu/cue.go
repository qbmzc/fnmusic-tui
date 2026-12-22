package feiniu

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"path"
	"slices"
	"time"
)

// Keep NAS file paths out of the saved playback queue.
type cueTrack struct {
	GUID      string `json:"guid"`
	Album     Named  `json:"album"`
	IsCue     bool   `json:"isCue"`
	DiscNo    Number `json:"discNo"`
	TrackNo   Number `json:"trackNo"`
	Duration  Number `json:"duration"`
	AudioSpec struct {
		Path string `json:"path"`
	} `json:"audioSpec"`
}

func (c *Client) cueAlbum(ctx context.Context, guid string) ([]cueTrack, error) {
	var tracks []cueTrack
	for page := 1; ; page++ {
		params := pageParams(page, 120)
		params.Set("albumGUID", guid)
		var result struct {
			List  []cueTrack `json:"list"`
			Total Number     `json:"total"`
		}
		if err := c.request(ctx, "GET", "/track/album-detail/list?"+params.Encode(), nil, &result); err != nil {
			return nil, err
		}
		tracks = append(tracks, result.List...)
		if len(result.List) == 0 || len(tracks) >= int(result.Total) {
			return tracks, nil
		}
	}
}

func (c *Client) CueOffset(ctx context.Context, track Track) (time.Duration, error) {
	if track.Album.GUID == "" || track.Duration <= 0 {
		return 0, errors.New("缺少专辑或曲目时长")
	}
	tracks, err := c.cueAlbum(ctx, track.Album.GUID)
	if err != nil {
		return 0, err
	}
	selected := slices.IndexFunc(tracks, func(t cueTrack) bool { return t.GUID == track.GUID })
	if selected < 0 || tracks[selected].AudioSpec.Path == "" {
		return 0, errors.New("专辑中找不到对应的音频文件")
	}
	target := tracks[selected]
	previous := cuePredecessors(tracks, target)
	// Metadata matching can split a single image across albums.
	if int(target.TrackNo) > len(previous)+1 {
		extra, err := c.otherCueAlbums(ctx, target.AudioSpec.Path, track.Album.GUID)
		if err != nil {
			return 0, err
		}
		previous = cuePredecessors(append(tracks, extra...), target)
	}
	var offset Number
	for _, t := range previous {
		if t.Duration <= 0 {
			return 0, errors.New("缺少前序 CUE 曲目时长")
		}
		offset += t.Duration
	}
	return time.Duration(offset) * time.Millisecond, nil
}

// Equal or absent track numbers retain the order returned by the album API.
func cuePredecessors(tracks []cueTrack, target cueTrack) []cueTrack {
	slices.SortStableFunc(tracks, func(a, b cueTrack) int {
		return cmp.Or(cmp.Compare(a.DiscNo, b.DiscNo), cmp.Compare(a.TrackNo, b.TrackNo))
	})
	var previous []cueTrack
	for _, t := range tracks {
		if t.GUID == target.GUID {
			break
		}
		if t.IsCue && t.AudioSpec.Path == target.AudioSpec.Path {
			previous = append(previous, t)
		}
	}
	return previous
}

func (c *Client) otherCueAlbums(ctx context.Context, file, album string) ([]cueTrack, error) {
	params := url.Values{"parentPath": {path.Dir(file)}}
	var result struct {
		Folder struct {
			Tracks []cueTrack `json:"tracks"`
		} `json:"folder"`
	}
	if err := c.request(ctx, "GET", "/folder-view/list?"+params.Encode(), nil, &result); err != nil {
		return nil, err
	}
	// Folder entries identify the file but omit track numbers.
	seen := map[string]bool{album: true}
	var tracks []cueTrack
	for _, t := range result.Folder.Tracks {
		if !t.IsCue || t.AudioSpec.Path != file || seen[t.Album.GUID] {
			continue
		}
		seen[t.Album.GUID] = true
		list, err := c.cueAlbum(ctx, t.Album.GUID)
		if err != nil {
			return nil, err
		}
		tracks = append(tracks, list...)
	}
	return tracks, nil
}
