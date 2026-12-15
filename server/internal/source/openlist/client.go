// Package openlist is a small client for the OpenList (AList fork) v4 API.
package openlist

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Config struct {
	// URL the server uses to reach OpenList, e.g. http://openlist:5244.
	URL string
	// URL written into PlayInfo for the app, e.g. http://192.168.1.20:5244.
	// Empty means same as URL.
	PublicURL string
	Username  string
	Password  string
	// Static token from OpenList settings; skips login when set.
	Token string
	// Max concurrent API requests (default 4).
	Concurrency int
	HTTPClient  *http.Client
}

type Entry struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	IsDir    bool      `json:"is_dir"`
	Modified time.Time `json:"modified"`
	Sign     string    `json:"sign"`
	Thumb    string    `json:"thumb"`
	Type     int       `json:"type"`
	RawURL   string    `json:"raw_url,omitempty"`
}

// APIError is a non-200 code inside OpenList's JSON envelope.
type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("openlist: %d %s", e.Code, e.Message) }

// IsNotFound reports whether err means the path does not exist.
func IsNotFound(err error) bool {
	var ae *APIError
	if !errors.As(err, &ae) {
		return false
	}
	m := strings.ToLower(ae.Message)
	return strings.Contains(m, "not found") || strings.Contains(m, "object not found")
}

type Client struct {
	cfg  Config
	http *http.Client
	sem  chan struct{}

	mu    sync.Mutex
	token string
}

func New(cfg Config) (*Client, error) {
	cfg.URL = strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	cfg.PublicURL = strings.TrimRight(strings.TrimSpace(cfg.PublicURL), "/")
	if cfg.URL == "" {
		return nil, errors.New("openlist: url is required")
	}
	if _, err := url.Parse(cfg.URL); err != nil {
		return nil, fmt.Errorf("openlist: bad url: %w", err)
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = cfg.URL
	}
	if cfg.Token == "" && cfg.Username == "" {
		return nil, errors.New("openlist: set a token or username/password")
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 4
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	return &Client{cfg: cfg, http: hc, sem: make(chan struct{}, cfg.Concurrency), token: cfg.Token}, nil
}

// List returns all entries of a directory, using OpenList's cache
// (refresh=false) so scanning never forces a storage re-read.
func (c *Client) List(ctx context.Context, dir string) ([]Entry, error) {
	var out struct {
		Content []Entry `json:"content"`
		Total   int     `json:"total"`
	}
	err := c.call(ctx, "/api/fs/list", map[string]any{
		"path": cleanPath(dir), "password": "", "page": 1, "per_page": 0, "refresh": false,
	}, &out)
	if err != nil {
		return nil, err
	}
	return out.Content, nil
}

// Get returns one entry including raw_url.
func (c *Client) Get(ctx context.Context, p string) (*Entry, error) {
	var e Entry
	if err := c.call(ctx, "/api/fs/get", map[string]any{"path": cleanPath(p), "password": ""}, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// FileURL is the OpenList download link (/d/...). public selects the
// app-facing base URL. sign is appended when non-empty (signing enabled).
func (c *Client) FileURL(p string, public bool, sign string) string {
	base := c.cfg.URL
	if public {
		base = c.cfg.PublicURL
	}
	u := base + "/d" + EscapePath(cleanPath(p))
	if sign != "" {
		u += "?sign=" + url.QueryEscape(sign)
	}
	return u
}

// AuthHeader is what the app must send with /d requests.
func (c *Client) AuthHeader(ctx context.Context) (string, error) {
	return c.ensureToken(ctx)
}

// Fetch downloads a small file (NFO, image, subtitle) up to maxBytes.
func (c *Client) Fetch(ctx context.Context, p string, maxBytes int64) ([]byte, error) {
	rc, err := c.Open(ctx, p)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBytes {
		return nil, fmt.Errorf("openlist: %s larger than %d bytes", p, maxBytes)
	}
	return b, nil
}

// Open streams a file through /d. Caller closes the reader.
func (c *Client) Open(ctx context.Context, p string) (io.ReadCloser, error) {
	tok, err := c.ensureToken(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.acquire(ctx); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.FileURL(p, false, ""), nil)
	if err != nil {
		c.release()
		return nil, err
	}
	req.Header.Set("Authorization", tok)
	res, err := c.http.Do(req)
	if err != nil {
		c.release()
		return nil, fmt.Errorf("openlist: get %s: %w", p, err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		c.release()
		return nil, fmt.Errorf("openlist: get %s: http %d", p, res.StatusCode)
	}
	return &releaseOnClose{ReadCloser: res.Body, release: c.release}, nil
}

type releaseOnClose struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (r *releaseOnClose) Close() error {
	err := r.ReadCloser.Close()
	r.once.Do(r.release)
	return err
}

func (c *Client) acquire(ctx context.Context) error {
	select {
	case c.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Client) release() { <-c.sem }

func (c *Client) ensureToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	tok := c.token
	c.mu.Unlock()
	if tok != "" {
		return tok, nil
	}
	return c.login(ctx)
}

// ErrBadLogin means the account or password is wrong.
var ErrBadLogin = errors.New("openlist: wrong username or password")

// VerifyLogin checks an account against the one the server uses. With a
// configured password it compares locally, so failed attempts never count
// towards OpenList's own sign-in lockout (which would lock the server out
// too); with a static token it asks OpenList.
func (c *Client) VerifyLogin(ctx context.Context, username, password string) error {
	if username == "" || password == "" {
		return ErrBadLogin
	}
	if c.cfg.Username != "" && !strings.EqualFold(username, c.cfg.Username) {
		return ErrBadLogin
	}
	if c.cfg.Password != "" {
		if subtle.ConstantTimeCompare([]byte(password), []byte(c.cfg.Password)) != 1 {
			return ErrBadLogin
		}
		return nil
	}
	err := c.CheckLogin(ctx, username, password)
	var ae *APIError
	if errors.As(err, &ae) {
		return ErrBadLogin
	}
	return err
}

// CheckLogin reports whether username/password log in to OpenList,
// without touching the client's own session.
func (c *Client) CheckLogin(ctx context.Context, username, password string) error {
	var out struct {
		Token string `json:"token"`
	}
	if err := c.do(ctx, "/api/auth/login", "", map[string]any{"username": username, "password": password}, &out); err != nil {
		return err
	}
	if out.Token == "" {
		return errors.New("openlist login: empty token")
	}
	return nil
}

// Username is the configured OpenList account ("" when a static token is used).
func (c *Client) Username() string { return c.cfg.Username }

func (c *Client) login(ctx context.Context) (string, error) {
	if c.cfg.Username == "" {
		return "", errors.New("openlist: token rejected and no username configured")
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := c.do(ctx, "/api/auth/login", "", map[string]any{
		"username": c.cfg.Username, "password": c.cfg.Password,
	}, &out); err != nil {
		return "", fmt.Errorf("openlist login: %w", err)
	}
	if out.Token == "" {
		return "", errors.New("openlist login: empty token")
	}
	c.mu.Lock()
	c.token = out.Token
	c.mu.Unlock()
	return out.Token, nil
}

// call performs an authenticated API call, logging in again once on 401.
func (c *Client) call(ctx context.Context, api string, body, out any) error {
	tok, err := c.ensureToken(ctx)
	if err != nil {
		return err
	}
	err = c.do(ctx, api, tok, body, out)
	var ae *APIError
	if errors.As(err, &ae) && ae.Code == http.StatusUnauthorized && c.cfg.Username != "" {
		c.mu.Lock()
		if c.token == tok {
			c.token = ""
		}
		c.mu.Unlock()
		if tok, err = c.login(ctx); err != nil {
			return err
		}
		return c.do(ctx, api, tok, body, out)
	}
	return err
}

// do sends one JSON request with retries on network errors and 5xx.
func (c *Client) do(ctx context.Context, api, token string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			wait := time.Duration(300<<(attempt-1)) * time.Millisecond
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		retry, err := c.once(ctx, api, token, payload, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retry || ctx.Err() != nil {
			return err
		}
	}
	return lastErr
}

func (c *Client) once(ctx context.Context, api, token string, payload []byte, out any) (retry bool, err error) {
	if err := c.acquire(ctx); err != nil {
		return false, err
	}
	defer c.release()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL+api, bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return true, fmt.Errorf("openlist %s: %w", api, err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return true, fmt.Errorf("openlist %s: http %d", api, res.StatusCode)
	}
	var env struct {
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<20)).Decode(&env); err != nil {
		return false, fmt.Errorf("openlist %s: bad response (http %d): %w", api, res.StatusCode, err)
	}
	if env.Code != http.StatusOK {
		// Envelope errors (not found, bad password…) are final; only transport
		// failures and HTTP 5xx are retried.
		return false, &APIError{Code: env.Code, Message: env.Message}
	}
	if out != nil && len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return false, fmt.Errorf("openlist %s: decode data: %w", api, err)
		}
	}
	return false, nil
}

func cleanPath(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

// EscapePath percent-encodes each path segment, keeping the slashes.
func EscapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

// Join joins an OpenList directory and a child name.
func Join(dir, name string) string {
	dir = cleanPath(dir)
	if dir == "/" {
		return "/" + name
	}
	return dir + "/" + name
}
