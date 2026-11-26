package feiniu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

func (c *Client) Cover(ctx context.Context, coverID string) ([]byte, error) {
	params := url.Values{"coverId": {coverID}, "size": {"512"}}
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+prefix+"/static/cover?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.AddCookie(&http.Cookie{Name: "music-token", Value: c.token})
	response, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("读取封面失败，请检查网络")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("封面返回 HTTP %d", response.StatusCode)
	}
	return io.ReadAll(response.Body)
}
