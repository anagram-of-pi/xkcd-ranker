package xkcd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestClientLatestAndClassify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/info.0.json":
			_, _ = w.Write([]byte(`{"num":1,"title":"Normal","alt":"alt","img":"https://imgs.xkcd.com/comics/normal.png","year":"2026","month":"12","day":"4"}`))
		case "/2/info.0.json":
			_, _ = w.Write([]byte(`{"num":2,"title":"Interactive","alt":"alt","img":"https://imgs.xkcd.com/comics/","extra_parts":{"inset":"<div></div>"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test", time.Second, 1<<20)
	latest, err := client.Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !latest.Rankable || latest.Num != 1 || latest.PublishedOn != "2026-12-04" {
		t.Fatalf("unexpected latest: %+v", latest)
	}

	interactive, err := client.ByNumber(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if interactive.Rankable {
		t.Fatalf("interactive comic marked rankable: %+v", interactive)
	}

	_, err = client.ByNumber(context.Background(), 404)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
