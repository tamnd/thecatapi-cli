package thecatapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/thecatapi-cli/thecatapi"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := thecatapi.NewClient()
	c.Rate = 0 // no pacing in the test

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := thecatapi.NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestListBreeds(t *testing.T) {
	payload := `[
		{"id":"abys","name":"Abyssinian","origin":"Egypt","description":"Active cat",
		 "temperament":"Active","life_span":"14 - 15",
		 "weight":{"imperial":"7 - 10","metric":"3 - 5"},
		 "indoor":0,"adaptability":5,"intelligence":5,"energy_level":5,"affection_level":5,
		 "wikipedia_url":"https://en.wikipedia.org/wiki/Abyssinian_(cat)"}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/breeds" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	c := thecatapi.NewClient()
	c.Rate = 0
	// Override the base URL by pointing at our test server
	// We do this by directly calling Get with a constructed URL
	body, err := c.Get(context.Background(), srv.URL+"/v1/breeds?limit=20")
	if err != nil {
		t.Fatal(err)
	}
	var breeds []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &breeds); err != nil {
		t.Fatal(err)
	}
	if len(breeds) != 1 {
		t.Fatalf("got %d breeds, want 1", len(breeds))
	}
	if breeds[0].ID != "abys" || breeds[0].Name != "Abyssinian" {
		t.Errorf("unexpected breed: %+v", breeds[0])
	}
}

func TestListImages(t *testing.T) {
	payload := `[
		{"id":"3u7","url":"https://cdn2.thecatapi.com/images/3u7.jpg","width":2592,"height":1952},
		{"id":"abc","url":"https://cdn2.thecatapi.com/images/abc.jpg","width":800,"height":600}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/images/search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	c := thecatapi.NewClient()
	c.Rate = 0
	body, err := c.Get(context.Background(), srv.URL+"/v1/images/search?limit=10")
	if err != nil {
		t.Fatal(err)
	}
	var images []thecatapi.Image
	if err := json.Unmarshal(body, &images); err != nil {
		t.Fatal(err)
	}
	if len(images) != 2 {
		t.Fatalf("got %d images, want 2", len(images))
	}
	if images[0].ID != "3u7" {
		t.Errorf("first image ID = %q, want 3u7", images[0].ID)
	}
	if images[0].Width != 2592 || images[0].Height != 1952 {
		t.Errorf("first image dims = %dx%d, want 2592x1952", images[0].Width, images[0].Height)
	}
}

func TestSearchBreeds(t *testing.T) {
	payload := `[
		{"id":"siam","name":"Siamese","origin":"Thailand","description":"Social cat",
		 "temperament":"Active","life_span":"12 - 15",
		 "weight":{"imperial":"8 - 10","metric":"4 - 5"},
		 "indoor":0,"adaptability":5,"intelligence":5,"energy_level":4,"affection_level":5}
	]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/breeds/search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		q := r.URL.Query().Get("q")
		if q != "siamese" {
			t.Errorf("q = %q, want siamese", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()

	c := thecatapi.NewClient()
	c.Rate = 0
	body, err := c.Get(context.Background(), srv.URL+"/v1/breeds/search?q=siamese")
	if err != nil {
		t.Fatal(err)
	}
	var breeds []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &breeds); err != nil {
		t.Fatal(err)
	}
	if len(breeds) != 1 || breeds[0].ID != "siam" {
		t.Errorf("unexpected search result: %+v", breeds)
	}
}

func TestGetNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := thecatapi.NewClient()
	c.Rate = 0

	_, err := c.Get(context.Background(), srv.URL)
	if err == nil {
		t.Error("expected error for 404, got nil")
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := thecatapi.NewClient()
	if c.Rate != 300*time.Millisecond {
		t.Errorf("Rate = %v, want 300ms", c.Rate)
	}
	if c.Retries != 5 {
		t.Errorf("Retries = %d, want 5", c.Retries)
	}
	if c.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
}
