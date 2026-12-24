package weknora

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBatchThreeLibraries(t *testing.T) {
	vis, _ := ParseVisibility("a,b", "c", "alice")
	var catalogs, searches atomic.Int32
	ready := make(chan struct{})
	c := &Client{Base: "http://upstream", Visibility: vis, MaxBytes: 1 << 20, Preview: 4}
	c.HTTP = &http.Client{Timeout: 3 * time.Second, Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		body := ""
		switch {
		case r.URL.Path == "/api/v1/knowledge-bases":
			catalogs.Add(1)
			body = `{"data":[{"id":"a","name":"同名","description":"仅内部使用","indexing_strategy":{"wiki_enabled":true}},{"id":"b","name":"同名","indexing_strategy":{"wiki_enabled":true}},{"id":"c","indexing_strategy":{"wiki_enabled":true}},{"id":"a","indexing_strategy":{"wiki_enabled":true}},{"id":"hidden","indexing_strategy":{"wiki_enabled":true}}]}`
		case strings.HasSuffix(r.URL.Path, "/wiki/search"):
			if searches.Add(1) == 3 {
				close(ready)
			}
			select {
			case <-ready:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			if r.URL.Query().Get("q") != `C\+\+|A\|B|OOM` || r.URL.Query().Get("limit") != "30" {
				t.Error(r.URL)
			}
			id := strings.Split(r.URL.Path, "/")[4]
			body = fmt.Sprintf(`{"pages":[{"status":"draft","slug":"x","content":"private"},{"slug":"one","status":"published","knowledge_base_id":%q,"title":"C++","content":"你好","source_refs":["ref"]},{"slug":"one","status":"published"},{"slug":"wide","status":"published","title":"C++"},{"slug":"two","status":"published","content":"A|B OOM","source_refs":[]}]}`, id)
			if id == "b" {
				body = `{"pages":[]}`
			}
		default:
			t.Error(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	b, e := ParseBatch(url.Values{"scope": {"all"}, "q": {"C++", "A|B", "OOM"}, "limit": {"2"}, "include_content": {"1"}})
	if e != nil {
		t.Fatal(e)
	}
	var audit BatchAudit
	got, e := c.SearchBatch(context.Background(), "alice", b, &audit)
	if e != nil || audit.Completed != 3 || catalogs.Load() != 1 || searches.Load() != 3 {
		t.Fatal(got, e, audit)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "仅内部") {
		t.Fatal(string(raw))
	}
	for i, lib := range got["results"].([]obj) {
		if lib["kb_id"] != string("abc"[i]) {
			t.Fatal(lib)
		}
		rows := lib["items"].([]obj)
		if i == 1 {
			if len(rows) != 0 {
				t.Fatal(rows)
			}
			continue
		}
		if len(rows) != 2 || rows[0]["content"] != "你" || rows[0]["truncated"] != true || rows[0]["source_refs"].([]string)[0] != "ref" || rows[1]["slug"] != "two" || rows[1]["content"] != nil {
			t.Fatal(rows)
		}
	}
}

func TestBatchBoundaries(t *testing.T) {
	for _, q := range []string{"scope=all", "scope=all&q=x&kb=a", "scope=single&q=a&limit=1&include_content=2", "scope=all&q=x&q=y&q=z&q=a", "scope=all&q=x&scope=all", "scope=all&q=x&include_content=0&include_content=1", "scope=all&q=+"} {
		v, _ := url.ParseQuery(q)
		if _, e := ParseBatch(v); e == nil {
			t.Error(q)
		}
	}
	c := wikiClient(t, func(r *http.Request) string { return `{"pages":[{"slug":"a","status":"published","content":"OOM"}]}` })
	c.SQLite = true
	var audit BatchAudit
	b := Batch{All: true, Limit: 5, Content: 1, Terms: []string{"OOM", "C++"}}
	got, err := c.SearchBatch(context.Background(), "bob", b, &audit)
	if err != nil || audit.Completed != 1 || audit.Libraries[0].Requests != 2 {
		t.Fatal(err, audit)
	}
	rows := got["results"].([]obj)[0]["items"].([]obj)
	if len(rows) != 1 || rows[0]["needs_detail"] != true {
		t.Fatal(rows)
	}
	c = wikiClient(t, func(r *http.Request) string {
		return `{"pages":[{"status":"published","slug":"x","knowledge_base_id":"other"}]}`
	})
	if got, err = c.SearchBatch(context.Background(), "alice", b, &BatchAudit{}); err == nil || got != nil {
		t.Fatal(got, err)
	}
}

func TestBatchSizeBudget(t *testing.T) {
	rows := []obj{{"content": strings.Repeat("中", 200000), "slug": "a"}, {"content": "ok", "slug": "b"}}
	results := []obj{{"items": rows}}
	if err := fitBatch(obj{"results": results}, results, &BatchAudit{Libraries: make([]LibraryAudit, 1)}); err != nil || rows[0]["preview_omitted"] != true || rows[0]["content"] != nil || rows[1]["content"] != "ok" {
		t.Fatal(err)
	}
}

func TestBatchCancelsWithoutPartialResults(t *testing.T) {
	vis, _ := ParseVisibility("a,b,c,d", "", "")
	var started atomic.Int32
	barrier := make(chan struct{})
	c := &Client{Base: "http://upstream", Visibility: vis, MaxBytes: 1 << 20}
	c.HTTP = &http.Client{Timeout: 3 * time.Second, Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/api/v1/knowledge-bases" {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"a","indexing_strategy":{"wiki_enabled":true}},{"id":"b","indexing_strategy":{"wiki_enabled":true}},{"id":"c","indexing_strategy":{"wiki_enabled":true}},{"id":"d","indexing_strategy":{"wiki_enabled":true}}]}`))}, nil
		}
		if started.Add(1) == 3 {
			close(barrier)
		}
		if strings.Contains(r.URL.Path, "/a/") {
			select {
			case <-barrier:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
			return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	var stats BatchAudit
	data, err := c.SearchBatch(context.Background(), "user", Batch{All: true, Limit: 5, Terms: []string{"query"}}, &stats)
	if data != nil || err == nil || started.Load() != 3 || stats.Libraries[0].State != "failed" || stats.Libraries[3].State != "not_started" || len(c.searchSlots) != 0 {
		t.Fatal(data, err, stats)
	}
}

func TestSearchLiteralAcrossRoutes(t *testing.T) {
	const term = "C++|[test]"
	for _, sqlite := range []bool{false, true} {
		want := `C\+\+\|\[test\]`
		if sqlite {
			want = term
		}
		var calls atomic.Int32
		c := wikiClient(t, func(r *http.Request) string {
			calls.Add(1)
			if got := r.URL.Query().Get("q"); got != want {
				t.Errorf("sqlite=%v: %q, want %q", sqlite, got, want)
			}
			return `{"pages":[]}`
		})
		c.SQLite = sqlite
		if _, err := c.Read(context.Background(), "kb_search", "bob", url.Values{"q": {term}}); err != nil {
			t.Fatal(err)
		}
		if _, err := c.SearchBatch(context.Background(), "bob", Batch{All: true, Limit: 5, Terms: []string{term}}, &BatchAudit{}); err != nil {
			t.Fatal(err)
		}
		if calls.Load() != 2 {
			t.Fatal(calls.Load())
		}
	}
}
