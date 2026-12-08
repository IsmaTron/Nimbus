package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	traktTestWebP = "RIFF\x10\x00\x00\x00WEBPVP8 a poster"
	traktTestJPEG = "\xFF\xD8\xFF\xE0 a poster"
	traktTestPNG  = "\x89PNG\r\n\x1a\n a poster"
)

// traktPosterServer is the Trakt of traktTestRoutes plus where the posters
// of its titles are and the image server they are on. extra replaces routes
// of the API and images the bytes of an image. It returns the connection
// and a count of the requests by path.
func traktPosterServer(t *testing.T, extra map[string]http.HandlerFunc, images map[string]string) (*Conn, func() map[string]int) {
	t.Helper()
	previousDir, previousURL := TraktPosterDir, traktPosterURL
	TraktPosterDir = filepath.Join(t.TempDir(), "trakt-posters")
	t.Cleanup(func() { TraktPosterDir, traktPosterURL = previousDir, previousURL })

	var (
		mu    sync.Mutex
		seen  = map[string]int{}
		base  string
		count = func(next http.HandlerFunc) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				seen[r.URL.Path]++
				mu.Unlock()
				next(w, r)
			}
		}
	)
	where := func(file string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "extended=images", r.URL.RawQuery)
			fmt.Fprintf(w, `{"title":"x","ids":{"trakt":1},"images":{"fanart":["%s/img/fanart.webp"],"poster":[%q]}}`, base, base+"/img/"+file)
		}
	}
	routes := traktTestRoutes()
	// Severance, Slow Horses and Dune have a poster each, of a different type
	routes["GET /shows/1"] = where("severance.webp")
	routes["GET /shows/3"] = where("slow-horses.webp")
	routes["GET /movies/7"] = where("dune.jpg")
	routes["GET /movies/90"] = where("wicked.png")
	// Sinners has none, Shogun is unknown, Heat's is on somebody else's
	// server and The Bear's is not an image
	routes["GET /movies/71"] = traktBody(`{"title":"Sinners","images":{"poster":[]}}`)
	routes["GET /shows/80"] = traktStatus(http.StatusNotFound)
	routes["GET /movies/70"] = traktBody(`{"title":"Heat","images":{"poster":["evil.example/heat.webp"]}}`)
	routes["GET /shows/91"] = where("the-bear.webp")
	for route, handler := range extra {
		routes[route] = handler
	}
	for route, handler := range routes {
		routes[route] = count(handler)
	}
	conn := newFakeTrakt(t, routes)
	base = conn.BaseURL
	traktPosterURL = func(raw string) (string, bool) { return raw, strings.HasPrefix(raw, base+"/") }

	// The image server is not the API: it must get no Client ID
	image := func(body string) http.HandlerFunc {
		return count(func(w http.ResponseWriter, r *http.Request) {
			assert.Empty(t, r.Header.Get("trakt-api-key"), "the Client ID went to the image server")
			assert.Equal(t, traktUserAgent, r.Header.Get("User-Agent"))
			fmt.Fprint(w, body)
		})
	}
	bodies := map[string]string{
		"/img/severance.webp":   traktTestWebP,
		"/img/slow-horses.webp": traktTestWebP,
		"/img/dune.jpg":         traktTestJPEG,
		"/img/wicked.png":       traktTestPNG,
		"/img/the-bear.webp":    "<html>not found</html>",
	}
	for path, body := range images {
		bodies[path] = body
	}
	for path, body := range bodies {
		routes["GET "+path] = image(body)
	}
	return conn, func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		copied := map[string]int{}
		for path, times := range seen {
			copied[path] = times
		}
		return copied
	}
}

func traktPosterFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(TraktPosterDir)
	if os.IsNotExist(err) {
		return []string{}
	}
	require.NoError(t, err)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names
}

func TestTraktPosters(t *testing.T) {
	conn, seen := traktPosterServer(t, nil, nil)
	query := traktEverything
	query.Posters = true

	report, err := TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	assert.Empty(t, report.Failed)

	// An episode has the poster of its show
	assert.Equal(t, "show-3.webp", report.Upcoming[0].Poster)
	assert.Equal(t, "show-1.webp", report.Upcoming[1].Poster)
	assert.Equal(t, "show-1.webp", report.History[0].Poster)
	// The type is the one of the bytes
	assert.Equal(t, "movie-7.jpg", report.History[1].Poster)
	assert.Equal(t, "movie-90.png", report.Trending.Movies[0].Poster)
	// Without a poster the title still comes
	assert.Equal(t, "Sinners", report.Watchlist[0].Title)
	assert.Empty(t, report.Watchlist[0].Poster)
	assert.Empty(t, report.Watchlist[1].Poster)
	assert.Empty(t, report.Watchlist[2].Poster)
	assert.Empty(t, report.Trending.Shows[0].Poster)

	assert.Equal(t, []string{"movie-7.jpg", "movie-90.png", "show-1.webp", "show-3.webp"}, traktPosterFiles(t))
	kept, err := os.ReadFile(filepath.Join(TraktPosterDir, "movie-7.jpg"))
	require.NoError(t, err)
	assert.Equal(t, traktTestJPEG, string(kept))
	for _, name := range traktPosterFiles(t) {
		assert.True(t, TraktPosterName.MatchString(name), name)
	}

	requests := seen()
	// Severance is there twice and is asked about once
	assert.Equal(t, 1, requests["/shows/1"])
	assert.Equal(t, 1, requests["/img/severance.webp"])
	// What is not Trakt's is never downloaded, and no fan art either
	assert.Equal(t, 1, requests["/movies/70"])
	assert.Zero(t, requests["/img/fanart.webp"])

	// The poster is in the JSON of a title, and its ID is not
	encoded, err := json.Marshal(report.History[1])
	require.NoError(t, err)
	assert.JSONEq(t, `{"kind":"movie","title":"Dune","year":2021,"slug":"dune-2021","season":0,"number":0,"watched_at":"2026-12-06T22:00:00.000Z","poster":"movie-7.jpg"}`, string(encoded))

	// The second report asks for no poster: the ones there are kept, and
	// the ones missing are not tried again so soon
	_, err = TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	again := seen()
	for _, path := range []string{"/shows/1", "/shows/3", "/movies/7", "/movies/90", "/movies/71", "/shows/80", "/movies/70", "/shows/91", "/img/severance.webp", "/img/the-bear.webp"} {
		assert.Equal(t, requests[path], again[path], path)
	}

	// Half a day later the missing ones are, and only they
	query.Now = traktTestNow.Add(13 * time.Hour)
	_, err = TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	later := seen()
	assert.Equal(t, 2, later["/movies/71"])
	assert.Equal(t, 2, later["/shows/80"])
	assert.Equal(t, 2, later["/img/the-bear.webp"])
	assert.Equal(t, 1, later["/shows/1"])
	assert.Equal(t, 1, later["/img/dune.jpg"])
}

func TestTraktPosters_NotAsked(t *testing.T) {
	// Without posters nothing about them is asked: an unknown route fails the test
	conn := newFakeTrakt(t, traktTestRoutes())
	previous := TraktPosterDir
	TraktPosterDir = filepath.Join(t.TempDir(), "trakt-posters")
	t.Cleanup(func() { TraktPosterDir = previous })

	report, err := TraktOverview(context.Background(), conn, traktEverything)
	require.NoError(t, err)
	assert.Empty(t, report.Upcoming[0].Poster)
	assert.Empty(t, traktPosterFiles(t))
}

func TestTraktPosters_Failures(t *testing.T) {
	// A poster over the limit is not kept, and a title Trakt fails on has
	// none: neither fails the report
	conn, seen := traktPosterServer(t,
		map[string]http.HandlerFunc{"GET /movies/7": traktStatus(http.StatusInternalServerError)},
		map[string]string{"/img/severance.webp": traktTestWebP + strings.Repeat("x", traktPosterMaxBytes)})
	query := TraktQuery{History: true, Posters: true, Now: traktTestNow}

	report, err := TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	assert.Empty(t, report.Failed)
	require.Len(t, report.History, 2)
	assert.Empty(t, report.History[0].Poster)
	assert.Empty(t, report.History[1].Poster)
	assert.Equal(t, 1, seen()["/img/severance.webp"])
	assert.Equal(t, 1, seen()["/movies/7"])
	// Not even the file written aside is left
	assert.Empty(t, traktPosterFiles(t))
}

func TestTraktPosters_OutOfTime(t *testing.T) {
	// With less time left than the posters leave for the report, it comes
	// without them, and they are not taken for missing: the next one has them
	conn, seen := traktPosterServer(t, nil, nil)
	query := TraktQuery{History: true, Posters: true, Now: traktTestNow}
	ctx, cancel := context.WithTimeout(context.Background(), traktPosterReserve-200*time.Millisecond)
	defer cancel()

	report, err := TraktOverview(ctx, conn, query)
	require.NoError(t, err)
	require.Len(t, report.History, 2)
	assert.Empty(t, report.History[0].Poster)
	assert.Empty(t, report.History[1].Poster)
	assert.Zero(t, seen()["/img/severance.webp"])
	assert.Empty(t, traktPosterFiles(t))

	report, err = TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	assert.Equal(t, "show-1.webp", report.History[0].Poster)
	assert.Equal(t, "movie-7.jpg", report.History[1].Poster)
}

func TestTraktPosters_Pruned(t *testing.T) {
	conn, _ := traktPosterServer(t, nil, nil)
	query := TraktQuery{History: true, Posters: true, Now: traktTestNow}
	require.NoError(t, os.MkdirAll(TraktPosterDir, 0o755))
	put := func(name string, age time.Duration, now time.Time) {
		path := filepath.Join(TraktPosterDir, name)
		require.NoError(t, os.WriteFile(path, []byte(traktTestWebP), 0o644))
		require.NoError(t, os.Chtimes(path, now.Add(-age), now.Add(-age)))
	}
	// A poster nobody has used in fifty days, one used ten days ago, one in
	// use that is as old, and a file that is not a poster
	put("movie-999.webp", 50*24*time.Hour, traktTestNow)
	put("movie-998.webp", 10*24*time.Hour, traktTestNow)
	put("show-1.webp", 50*24*time.Hour, traktTestNow)
	put("notes.txt", 50*24*time.Hour, traktTestNow)

	report, err := TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	assert.Equal(t, "show-1.webp", report.History[0].Poster)
	assert.Equal(t, []string{"movie-7.jpg", "movie-998.webp", "notes.txt", "show-1.webp"}, traktPosterFiles(t))
	// Using a poster is what keeps it
	info, err := os.Stat(filepath.Join(TraktPosterDir, "show-1.webp"))
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(traktTestNow), info.ModTime().String())

	// Once a day is enough
	query.Now = traktTestNow.Add(time.Hour)
	put("movie-997.webp", 50*24*time.Hour, query.Now)
	_, err = TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	assert.Contains(t, traktPosterFiles(t), "movie-997.webp")
	query.Now = traktTestNow.Add(25 * time.Hour)
	_, err = TraktOverview(context.Background(), conn, query)
	require.NoError(t, err)
	assert.NotContains(t, traktPosterFiles(t), "movie-997.webp")
	assert.Contains(t, traktPosterFiles(t), "movie-998.webp")
}

func TestTraktPosterURL(t *testing.T) {
	for raw, want := range map[string]string{
		"walter-r2.trakt.tv/images/shows/000/001/390/posters/thumb/93df9cd612.jpg.webp": "https://walter-r2.trakt.tv/images/shows/000/001/390/posters/thumb/93df9cd612.jpg.webp",
		"https://media.trakt.tv/a.webp": "https://media.trakt.tv/a.webp",
		" trakt.tv/a.webp ":             "https://trakt.tv/a.webp",
		"WALTER.TRAKT.TV/a.webp":        "https://WALTER.TRAKT.TV/a.webp",
	} {
		got, ok := traktPosterURL(raw)
		assert.True(t, ok, raw)
		assert.Equal(t, want, got)
	}
	for _, raw := range []string{
		"",
		"http://walter.trakt.tv/a.webp",
		"evil.example/trakt.tv/a.webp",
		"nottrakt.tv/a.webp",
		"trakt.tv.evil.example/a.webp",
		"https://user@walter.trakt.tv/a.webp",
		"file:///etc/passwd",
		"169.254.169.254/latest/meta-data",
		"localhost:8080/a.webp",
	} {
		_, ok := traktPosterURL(raw)
		assert.False(t, ok, raw)
	}
}

func TestTraktImageType(t *testing.T) {
	assert.Equal(t, "webp", traktImageType([]byte(traktTestWebP)))
	assert.Equal(t, "jpg", traktImageType([]byte(traktTestJPEG)))
	assert.Equal(t, "png", traktImageType([]byte(traktTestPNG)))
	for _, other := range []string{"", "RIFF", "RIFF\x10\x00\x00\x00WAVEfmt ", "<svg xmlns=\"http://www.w3.org/2000/svg\"/>", "GIF89a", "<html>"} {
		assert.Empty(t, traktImageType([]byte(other)), other)
	}
}
