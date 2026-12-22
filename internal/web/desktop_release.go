package web

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

func desktopReleaseFeed() http.HandlerFunc {
	const upstream = "https://api.github.com/repos/ImSoheilPx/operagram-desktop-client/releases/latest"
	const limit = 512 << 10
	client := &http.Client{Timeout: 8 * time.Second}
	var mu sync.Mutex
	var body []byte
	var refreshAfter time.Time

	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if time.Now().After(refreshAfter) {
			refreshAfter = time.Now().Add(time.Minute)
			req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstream, nil)
			if err == nil {
				req.Header.Set("Accept", "application/vnd.github+json")
				req.Header.Set("User-Agent", "OperaGram-Release-Feed")
				if res, err := client.Do(req); err == nil {
					defer res.Body.Close()
					if res.StatusCode == http.StatusOK {
						raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
						var release struct {
							Tag string `json:"tag_name"`
						}
						if err == nil && len(raw) <= limit && json.Unmarshal(raw, &release) == nil && release.Tag != "" {
							body = raw
							refreshAfter = time.Now().Add(5 * time.Minute)
						}
					}
				}
			}
		}
		cached := body
		mu.Unlock()
		if len(cached) == 0 {
			http.Error(w, "Release feed unavailable", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=60")
		_, _ = w.Write(cached)
	}
}
