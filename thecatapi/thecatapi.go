// Package thecatapi is the library behind the thecatapi command line:
// the HTTP client, request shaping, and the typed data models for The Cat API.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
// Build your endpoint calls and JSON decoding on top of it.
package thecatapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultUserAgent identifies the client to The Cat API.
const DefaultUserAgent = "thecatapi-cli/dev (+https://github.com/tamnd/thecatapi-cli)"

// Host is the API host this client talks to.
const Host = "api.thecatapi.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Breed represents a cat breed from The Cat API.
type Breed struct {
	ID           string `kit:"id" json:"id"`
	Name         string `json:"name"`
	Origin       string `json:"origin"`
	Description  string `json:"description"`
	Temperament  string `json:"temperament"`
	LifeSpan     string `json:"life_span"`
	WeightMetric string `json:"weight_metric"`
	Indoor       int    `json:"indoor"`
	Adaptability int    `json:"adaptability"`
	Intelligence int    `json:"intelligence"`
	EnergyLevel  int    `json:"energy_level"`
	Affection    int    `json:"affection_level"`
	WikipediaURL string `json:"wikipedia_url"`
}

// Image represents a cat image from The Cat API.
type Image struct {
	ID     string `kit:"id" json:"id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// wireBreed is the raw JSON shape from the API.
type wireBreed struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Origin      string          `json:"origin"`
	Description string          `json:"description"`
	Temperament string          `json:"temperament"`
	LifeSpan    string          `json:"life_span"`
	Weight      json.RawMessage `json:"weight"`
	Indoor      int             `json:"indoor"`
	Adaptability int            `json:"adaptability"`
	Intelligence int            `json:"intelligence"`
	EnergyLevel  int            `json:"energy_level"`
	Affection    int            `json:"affection_level"`
	WikipediaURL string         `json:"wikipedia_url"`
}

func (w wireBreed) toBreed() *Breed {
	var weight struct {
		Metric string `json:"metric"`
	}
	_ = json.Unmarshal(w.Weight, &weight)
	return &Breed{
		ID:           w.ID,
		Name:         w.Name,
		Origin:       w.Origin,
		Description:  w.Description,
		Temperament:  w.Temperament,
		LifeSpan:     w.LifeSpan,
		WeightMetric: weight.Metric,
		Indoor:       w.Indoor,
		Adaptability: w.Adaptability,
		Intelligence: w.Intelligence,
		EnergyLevel:  w.EnergyLevel,
		Affection:    w.Affection,
		WikipediaURL: w.WikipediaURL,
	}
}

// Client talks to The Cat API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 300ms
// minimum gap between requests, and five retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      300 * time.Millisecond,
		Retries:   5,
	}
}

// Get fetches url and returns the response body.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// ListBreeds returns up to limit breeds from the API.
func (c *Client) ListBreeds(ctx context.Context, limit int) ([]*Breed, error) {
	url := fmt.Sprintf("%s/v1/breeds?limit=%d", BaseURL, limit)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var wires []wireBreed
	if err := json.Unmarshal(body, &wires); err != nil {
		return nil, fmt.Errorf("decode breeds: %w", err)
	}
	out := make([]*Breed, len(wires))
	for i, w := range wires {
		out[i] = w.toBreed()
	}
	return out, nil
}

// SearchBreeds searches breeds by name query.
func (c *Client) SearchBreeds(ctx context.Context, query string) ([]*Breed, error) {
	url := fmt.Sprintf("%s/v1/breeds/search?q=%s", BaseURL, query)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var wires []wireBreed
	if err := json.Unmarshal(body, &wires); err != nil {
		return nil, fmt.Errorf("decode breeds: %w", err)
	}
	out := make([]*Breed, len(wires))
	for i, w := range wires {
		out[i] = w.toBreed()
	}
	return out, nil
}

// GetBreed fetches a single breed by its ID.
func (c *Client) GetBreed(ctx context.Context, id string) (*Breed, error) {
	url := fmt.Sprintf("%s/v1/breeds/%s", BaseURL, id)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var w wireBreed
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("decode breed: %w", err)
	}
	return w.toBreed(), nil
}

// GetImage fetches a single image by its ID.
func (c *Client) GetImage(ctx context.Context, id string) (*Image, error) {
	url := fmt.Sprintf("%s/v1/images/%s", BaseURL, id)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var img Image
	if err := json.Unmarshal(body, &img); err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return &img, nil
}

// ListImages returns up to limit cat images, optionally filtered by breed ID.
func (c *Client) ListImages(ctx context.Context, limit int, breedID string) ([]*Image, error) {
	u := fmt.Sprintf("%s/v1/images/search?limit=%d", BaseURL, limit)
	if breedID != "" {
		u += "&breed_ids=" + breedID
	}
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var images []*Image
	if err := json.Unmarshal(body, &images); err != nil {
		return nil, fmt.Errorf("decode images: %w", err)
	}
	return images, nil
}
