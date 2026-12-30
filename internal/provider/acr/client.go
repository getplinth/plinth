package acr

import (
	"bytes"
	"context"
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

// apiVersion of the Microsoft.ContainerRegistry management API.
const apiVersion = "2023-07-01"

type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string { return fmt.Sprintf("azure API %d: %s", e.Status, e.Message) }

func isNotFound(err error) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// client calls Azure's management API for one registry, signed in as an app
// registration (client ID and secret).
type client struct {
	login, management *url.URL // overridden in tests
	tenant, id        string
	secret            string
	registry          string // resource ID: /subscriptions/…/registries/<name>
	hc                *http.Client
	poll              time.Duration

	mu      sync.Mutex
	token   string
	expires time.Time
}

func newHTTPClient() *http.Client {
	// A redirect could carry the secret or the token to another host.
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: noRedirect}
}

func (c *client) send(req *http.Request) (*http.Response, []byte, error) {
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("acr: %s %s: %w", req.Method, req.URL.Path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp, data, err
}

func (c *client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	u := *c.login
	u.Path = "/" + c.tenant + "/oauth2/v2.0/token"
	form := url.Values{
		"grant_type": {"client_credentials"}, "client_id": {c.id}, "client_secret": {c.secret},
		"scope": {"https://management.azure.com/.default"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, data, err := c.send(req)
	if err != nil {
		return "", err
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(data, &out)
	if resp.StatusCode != http.StatusOK || out.AccessToken == "" {
		// Only the first line: the rest is tracing IDs.
		reason, _, _ := strings.Cut(out.Description, "\r\n")
		return "", fmt.Errorf("acr: sign in failed (%d %s): %s", resp.StatusCode, out.Error, reason)
	}
	c.token, c.expires = out.AccessToken, time.Now().Add(time.Duration(out.ExpiresIn)*time.Second-time.Minute)
	return c.token, nil
}

// request sends one authenticated call to an absolute management URL.
func (c *client) request(ctx context.Context, method, target string, body, out any) (*http.Response, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, data, err := c.send(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		var m struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		msg := strings.TrimSpace(string(data))
		if json.Unmarshal(data, &m) == nil && m.Error.Message != "" {
			msg = m.Error.Message
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return resp, &apiError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil && resp.StatusCode != http.StatusAccepted && len(data) > 0 {
		return resp, json.Unmarshal(data, out)
	}
	return resp, nil
}

// url addresses the registry itself (path "") or something under it.
func (c *client) url(path string) string {
	u := *c.management
	u.Path = c.registry + path
	u.RawQuery = "api-version=" + apiVersion
	return u.String()
}

// wait sleeps between polls.
func (c *client) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(c.poll):
		return nil
	}
}

// result runs a POST that Azure may answer later: "202 Accepted" with the
// address to ask again.
func (c *client) result(ctx context.Context, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	resp, err := c.request(ctx, http.MethodPost, c.url(path), body, out)
	for err == nil && resp.StatusCode == http.StatusAccepted {
		next, perr := url.Parse(resp.Header.Get("Location"))
		if perr != nil || next.Scheme != c.management.Scheme || next.Host != c.management.Host {
			return errors.New("acr: Azure answered without a usable address to check back on")
		}
		if err = c.wait(ctx); err != nil {
			break
		}
		resp, err = c.request(ctx, http.MethodGet, next.String(), nil, out)
	}
	return err
}
