package capabilities

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(url string) *Client {
	return &Client{BaseURL: url, HTTP: http.DefaultClient, Retries: 2, Backoff: time.Millisecond}
}

// pagedServer serves names in pages of two and rejects a changed filter on a
// follow-up page, like the real API.
func pagedServer(t *testing.T, names []string, trailingToken bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		start := 0
		if tok := q.Get("nextToken"); tok != "" {
			if q.Get("sortOrder") != "asc" || q.Get("maxResults") != "1000" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			start, _ = strconv.Atoi(tok)
		}
		end := min(start+2, len(names))
		items := []map[string]any{}
		for _, n := range names[start:end] {
			items = append(items, map[string]any{"id": n, "name": n})
		}
		resp := map[string]any{"items": items, "totalCount": len(names)}
		if end < len(names) || trailingToken {
			resp["nextToken"] = strconv.Itoa(end)
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
}

func TestItemsFollowsTokensWithIdenticalFilters(t *testing.T) {
	srv := pagedServer(t, []string{"Rupert", "Gerald", "Arthur", "Rupert2", "Gerald2"}, false)
	defer srv.Close()

	items, err := newTestClient(srv.URL).Items(context.Background(), EndpointAPI)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 || items[4].Name != "Gerald2" {
		t.Fatalf("items = %+v", items)
	}
}

func TestItemsStopsAtTotalCountDespiteTrailingToken(t *testing.T) {
	srv := pagedServer(t, []string{"Rupert", "Gerald"}, true)
	defer srv.Close()

	items, err := newTestClient(srv.URL).Items(context.Background(), EndpointAPI)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
}

func TestItemsFailsWhenCrawlEndsShort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"items":[{"id":"Rupert"}],"totalCount":3}`)
	}))
	defer srv.Close()

	if _, err := newTestClient(srv.URL).Items(context.Background(), EndpointAPI); err == nil {
		t.Fatal("expected an error for a partial crawl")
	}
}

func TestRetriesServerErrorsThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = fmt.Fprint(w, `{"items":[{"regionName":"eu-west-2","longName":"Europe (London)","partition":"aws"}]}`)
	}))
	defer srv.Close()

	regions, err := crawl[Region](context.Background(), newTestClient(srv.URL), "regions", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 1 || regions[0].RegionName != "eu-west-2" {
		t.Fatalf("regions = %+v", regions)
	}
}

func TestDoesNotRetryClientErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	if _, err := newTestClient(srv.URL).Items(context.Background(), "nope"); err == nil {
		t.Fatal("expected an error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1", calls.Load())
	}
}

func TestGivesUpOnATokenLoop(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = fmt.Fprint(w, `{"items":[{"id":"Rupert"}],"nextToken":"again"}`)
	}))
	defer srv.Close()

	if _, err := crawl[Item](context.Background(), newTestClient(srv.URL), "regions", nil); err == nil {
		t.Fatal("expected an error for a crawl that never ends")
	}
	if calls.Load() > maxPages {
		t.Fatalf("made %d requests, want at most %d", calls.Load(), maxPages)
	}
}

func TestFetchFailsWholeCrawlWhenOneEndpointFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+EndpointCloudFormation {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = fmt.Fprint(w, `{"items":[]}`)
	}))
	defer srv.Close()

	if _, err := newTestClient(srv.URL).Fetch(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
}
