package weknora

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Parse once so admission and execution use exactly the same scope.
type Batch struct {
	All            bool
	KB             string
	Terms          []string
	Limit, Content int
}

func ParseBatch(q url.Values) (Batch, error) {
	var b Batch
	for key, values := range q {
		switch key {
		case "q":
			if len(values) < 1 || len(values) > 3 {
				return b, invalid
			}
		case "scope", "kb", "limit", "include_content":
			if len(values) != 1 {
				return b, invalid
			}
		default:
			return b, invalid
		}
	}
	for _, term := range q["q"] {
		term = strings.TrimSpace(term)
		if term == "" || !utf8.ValidString(term) || utf8.RuneCountInString(term) > 512 || strings.ContainsRune(term, 0) {
			return b, invalid
		}
		if !slices.Contains(b.Terms, term) {
			b.Terms = append(b.Terms, term)
		}
	}
	if len(b.Terms) == 0 {
		return b, invalid
	}
	b.All = q.Get("scope") == "all"
	b.KB = q.Get("kb")
	if (b.All && q.Has("kb")) || (!b.All && q.Get("scope") != "single") {
		return b, invalid
	}
	var err error
	b.Limit, err = number(q, "limit", 5, 20)
	if err != nil {
		return b, err
	}
	if q.Has("include_content") {
		b.Content, err = strconv.Atoi(q.Get("include_content"))
		if err != nil || b.Content < 0 || b.Content > min(3, b.Limit) {
			return b, invalid
		}
	}
	return b, nil
}

type BatchAudit struct {
	Planned   int            `json:"planned"`
	Completed int            `json:"completed"`
	LibraryMS int64          `json:"library_ms"`
	Libraries []LibraryAudit `json:"libraries"`
}
type LibraryAudit struct {
	ID           string `json:"kb_id"`
	State        string `json:"state"`
	WaitMS       int64  `json:"wait_ms"`
	SearchMS     int64  `json:"search_ms"`
	Requests     int    `json:"requests"`
	Hits         int    `json:"hits"`
	WindowFull   bool   `json:"window_full"`
	ContentBytes int    `json:"content_bytes"`
}

func (c *Client) SearchBatch(ctx context.Context, user string, b Batch, audit *BatchAudit) (obj, error) {
	*audit = BatchAudit{}
	start := time.Now()
	if c.HTTP.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.HTTP.Timeout)
		defer cancel()
	}
	libs, err := c.visibleLibraries(ctx, user)
	audit.LibraryMS = time.Since(start).Milliseconds()
	if err != nil {
		return nil, err
	}
	scope := "all"
	if !b.All {
		scope = "single"
		k, data, e := matchLibrary(libs, b.KB)
		if e != nil {
			return data, e
		}
		libs = []library{k}
	}
	audit.Planned = len(libs)
	audit.Libraries = make([]LibraryAudit, len(libs))
	results := make([]obj, len(libs))
	for i, k := range libs {
		audit.Libraries[i] = LibraryAudit{ID: k.ID, State: "not_started"}
	}
	c.searchOnce.Do(func() { c.searchSlots = make(chan struct{}, 16) })
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var failed sync.Once
	var firstErr error
	jobs := make(chan int)
	queued := time.Now()
	for range min(3, len(libs)) {
		wg.Go(func() {
			for i := range jobs {
				select {
				case <-ctx.Done():
					return
				case c.searchSlots <- struct{}{}:
				}
				if ctx.Err() != nil {
					<-c.searchSlots
					return
				}
				stat := &audit.Libraries[i]
				t := time.Now()
				stat.WaitMS = t.Sub(queued).Milliseconds()
				data, e := c.searchLibrary(ctx, libs[i], b, stat)
				stat.SearchMS = time.Since(t).Milliseconds()
				<-c.searchSlots
				if e != nil {
					stat.State = "cancelled"
					failed.Do(func() { stat.State = "failed"; firstErr = e; cancel() })
					return
				}
				stat.State = "ok"
				results[i] = data
			}
		})
	}
dispatch:
	for i := range libs {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	wg.Wait()
	for _, a := range audit.Libraries {
		if a.State == "ok" {
			audit.Completed++
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}
	if ctx.Err() != nil || audit.Completed != len(libs) {
		return nil, upstream
	}
	data := obj{
		"scope": scope, "queries": b.Terms, "results": results,
		"planned_kb_count": len(libs), "successful_kb_count": audit.Completed,
		"failed_kb_count": 0, "coverage_complete": true,
	}
	if err := fitBatch(data, results, audit); err != nil {
		return nil, err
	}
	return data, nil
}

type hit struct {
	page
	KBID    string          `json:"knowledge_base_id"`
	Sources json.RawMessage `json:"source_refs"`
	Matches []string        `json:"-"`
}

func (c *Client) searchLibrary(ctx context.Context, k library, b Batch, stat *LibraryAudit) (obj, error) {
	window := min(50, b.Limit*3)
	if len(b.Terms) > 1 {
		window = min(50, max(30, b.Limit*3*len(b.Terms)))
	}
	patterns := b.Terms
	if !c.SQLite {
		escaped := make([]string, len(b.Terms))
		for i, v := range b.Terms {
			escaped[i] = regexp.QuoteMeta(v)
		}
		patterns = []string{strings.Join(escaped, "|")}
	}
	seen := map[string]bool{}
	hits := []hit{}
	for _, pattern := range patterns {
		if ctx.Err() != nil {
			return nil, upstream
		}
		var resp struct{ Pages *[]hit }
		stat.Requests++
		err := c.get(ctx, "knowledgebase/"+url.PathEscape(k.ID)+"/wiki/search", url.Values{"q": {pattern}, "limit": {strconv.Itoa(window)}}, &resp)
		if err != nil {
			return nil, err
		}
		if resp.Pages == nil {
			return nil, upstream
		}
		stat.WindowFull = stat.WindowFull || len(*resp.Pages) >= window
		for _, p := range *resp.Pages {
			if p.Status != "published" {
				continue
			}
			if _, e := slugPath(p.Slug); e != nil || p.KBID != "" && p.KBID != k.ID {
				return nil, upstream
			}
			if seen[p.Slug] {
				continue
			}
			seen[p.Slug] = true
			for _, field := range []string{p.Title, p.Slug, p.Summary, p.Content} {
				lower := strings.ToLower(field)
				for _, term := range b.Terms {
					if !slices.Contains(p.Matches, term) && strings.Contains(lower, strings.ToLower(term)) {
						p.Matches = append(p.Matches, term)
					}
				}
			}
			hits = append(hits, p)
		}
	}
	rows := []obj{}
	covered := map[string]bool{}
	selected := map[string]bool{}
	add := func(p hit) error {
		if selected[p.Slug] || len(rows) >= b.Limit {
			return nil
		}
		selected[p.Slug] = true
		for _, m := range p.Matches {
			covered[m] = true
		}
		item := summary(p.page)
		item["matched_queries"] = append([]string{}, p.Matches...)
		if len(rows) < b.Content {
			if len(p.Sources) != 0 && json.Unmarshal(p.Sources, &p.Refs) != nil {
				return upstream
			}
			c.preview(item, p.page)
			if len(p.Sources) == 0 || string(p.Sources) == "null" || strings.TrimSpace(p.Content) == "" {
				item["needs_detail"] = true
			}
		}
		rows = append(rows, item)
		return nil
	}
	// Keep the upstream order except for reserving a hit per uncovered term.
	if len(b.Terms) > 1 {
		for _, term := range b.Terms {
			if covered[term] {
				continue
			}
			for _, p := range hits {
				if slices.Contains(p.Matches, term) {
					if err := add(p); err != nil {
						return nil, err
					}
					break
				}
			}
		}
	}
	for _, p := range hits {
		if err := add(p); err != nil {
			return nil, err
		}
	}
	stat.Hits = len(rows)
	return obj{
		"kb_id": k.ID, "kb_name": k.Name, "status": "ok",
		"hit_count": len(rows), "items": rows, "window_full": stat.WindowFull,
		"candidate_window_exhausted": stat.WindowFull && len(rows) < b.Limit,
	}, nil
}

// Reserve space for every summary first, then assign previews round-robin.
// Keep the serialized result below the CLI's 8 MiB response limit.
func fitBatch(data obj, results []obj, audit *BatchAudit) error {
	const maxJSON = 8<<20 - 1
	const previewBudget = 512 << 10
	type detail struct {
		item    obj
		content string
		refs    any
	}
	var rounds [3][]detail
	for _, res := range results {
		for j, item := range res["items"].([]obj) {
			content, ok := item["content"].(string)
			if !ok {
				continue
			}
			rounds[j] = append(rounds[j], detail{item, content, item["source_refs"]})
			delete(item, "content")
			delete(item, "source_refs")
			item["preview_omitted"] = true
		}
	}
	raw, err := json.Marshal(data)
	if err != nil || len(raw) > maxJSON {
		return Failure{502, "BATCH_RESPONSE_TOO_LARGE"}
	}
	remaining := min(maxJSON-len(raw), previewBudget)
	for _, round := range rounds {
		for _, d := range round {
			before, _ := json.Marshal(d.item)
			d.item["content"] = d.content
			d.item["source_refs"] = d.refs
			delete(d.item, "preview_omitted")
			after, _ := json.Marshal(d.item)
			delta := len(after) - len(before)
			if delta > remaining {
				delete(d.item, "content")
				delete(d.item, "source_refs")
				d.item["preview_omitted"] = true
			} else {
				remaining -= delta
			}
		}
	}
	for i, res := range results {
		for _, item := range res["items"].([]obj) {
			if v, ok := item["content"].(string); ok {
				audit.Libraries[i].ContentBytes += len(v)
			}
		}
	}
	return nil
}
