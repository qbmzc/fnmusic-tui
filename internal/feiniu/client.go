package feiniu

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const prefix = "/music/api/v1"

// Number accepts the number/string representation used by the music API.
type Number int64

func (n *Number) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	v, err := strconv.ParseInt(strings.Trim(string(b), `"`), 10, 64)
	if err != nil {
		return err
	}
	*n = Number(v)
	return nil
}

type Named struct {
	GUID    string `json:"guid,omitempty"`
	Name    string `json:"name"`
	CoverID string `json:"coverId"`
}
type Track struct {
	GUID      string  `json:"guid"`
	Title     string  `json:"title"`
	CoverID   string  `json:"coverId"`
	Duration  Number  `json:"duration"`
	Album     Named   `json:"album"`
	Artists   []Named `json:"artists"`
	Favorite  bool    `json:"isFavorite"`
	IsCue     bool    `json:"isCue,omitempty"`
	AudioSpec struct {
		Format     string `json:"format"`
		SampleRate Number `json:"sampleRate"`
		BitDepth   Number `json:"bitDepth"`
	} `json:"audioSpec"`
}

func (t Track) Artist() string {
	names := make([]string, len(t.Artists))
	for i, a := range t.Artists {
		names[i] = a.Name
	}
	return strings.Join(names, " / ")
}
func (t Track) Spec() string {
	parts := []string{strings.ToUpper(t.AudioSpec.Format)}
	if t.AudioSpec.BitDepth > 0 {
		parts = append(parts, fmt.Sprintf("%d bit", t.AudioSpec.BitDepth))
	}
	if t.AudioSpec.SampleRate > 0 {
		parts = append(parts, fmt.Sprintf("%.1f kHz", float64(t.AudioSpec.SampleRate)/1000))
	}
	return strings.Join(parts, " · ")
}

type Page struct {
	List  []Track `json:"list"`
	Total Number  `json:"total"`
}
type Client struct {
	base  string
	token string
	http  *http.Client
}

func New(server, token string) (*Client, error) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	server = strings.TrimSuffix(server, prefix)
	u, err := url.Parse(server)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("服务器地址应为 http(s)://主机[:端口]，不含账号、查询参数或片段")
	}
	c := &Client{base: server, token: token}
	c.http = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("服务器重定向次数过多")
		}
		// Comparing every hop prevents credentials being restored later in a CDN chain.
		last := via[len(via)-1]
		req.Header.Del("Cookie")
		if sameOrigin(last.URL, req.URL) {
			if cookie := last.Header.Get("Cookie"); cookie != "" {
				req.Header.Set("Cookie", cookie)
			}
		}
		return nil
	}}
	return c, nil
}
func sameOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return strings.EqualFold(a.Scheme, b.Scheme) && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}
func (c *Client) Server() string { return c.base }
func (c *Client) request(ctx context.Context, method, path string, data any, out any) error {
	var body bytes.Buffer
	if data != nil {
		if err := json.NewEncoder(&body).Encode(data); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+prefix+path, &body)
	if err != nil {
		return err
	}
	if data != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.AddCookie(&http.Cookie{Name: "music-token", Value: c.token})
	}
	res, err := c.http.Do(req)
	if err != nil {
		return errors.New("连接服务器失败，请检查地址与网络")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return errors.New("登录已失效，请运行 fnmusic-tui login")
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("服务器返回 HTTP %d", res.StatusCode)
	}
	var envelope struct {
		Code Number          `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("无法解析服务器响应: %w", err)
	}
	if envelope.Code == 120001 {
		return errors.New("用户名或密码错误")
	}
	if envelope.Code != 0 {
		return fmt.Errorf("飞牛接口错误 %d: %s", envelope.Code, envelope.Msg)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(envelope.Data, out)
}
func (c *Client) Login(ctx context.Context, user, password, device string) (string, error) {
	hash := sha256.Sum256([]byte(password))
	var result struct {
		Token string `json:"userToken"`
	}
	err := c.request(ctx, "POST", "/user/password-login", map[string]string{"username": user, "password": hex.EncodeToString(hash[:]), "deviceId": device}, &result)
	if err != nil {
		return "", err
	}
	if result.Token == "" {
		return "", errors.New("登录响应未包含 userToken")
	}
	return result.Token, nil
}
func pageParams(page, size int) url.Values {
	return url.Values{"page": {strconv.Itoa(page)}, "size": {strconv.Itoa(size)}}
}

func (c *Client) Tracks(ctx context.Context, query string, page, size int) (Page, error) {
	params := pageParams(page, size)
	path := "/track/list"
	if query != "" {
		path = "/search/track"
		params.Set("q", query)
	}
	var result Page
	err := c.request(ctx, "GET", path+"?"+params.Encode(), nil, &result)
	return result, err
}
func (c *Client) Stream(ctx context.Context, guid string) (string, map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.base+prefix+"/track/stream?"+url.Values{"guid": {guid}}.Encode(), nil)
	if err != nil {
		return "", nil, err
	}
	req.AddCookie(&http.Cookie{Name: "music-token", Value: c.token})
	req.Header.Set("Range", "bytes=0-0")
	res, err := c.http.Do(req)
	if err != nil {
		return "", nil, errors.New("解析音频地址失败，请检查网络")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 && res.StatusCode != 206 {
		return "", nil, fmt.Errorf("音频流返回 HTTP %d", res.StatusCode)
	}
	headers := map[string]string{}
	if cookie := res.Request.Header.Get("Cookie"); cookie != "" {
		headers["Cookie"] = cookie
	}
	return res.Request.URL.String(), headers, nil
}
