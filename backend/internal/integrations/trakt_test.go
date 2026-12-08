package integrations

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nimbus/backend/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const traktTestClient = "client-id"

var traktTestNow = time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)

// traktPage answers a paginated list with its total in the header
func traktPage(total int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Pagination-Item-Count", fmt.Sprint(total))
		fmt.Fprint(w, body)
	}
}

func traktStatus(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }
}

func traktBody(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }
}

// A profile that follows five shows: one airs in two days, one tomorrow, one
// has ended, one aired last week and one is gone from Trakt
func traktTestRoutes() map[string]http.HandlerFunc {
	return map[string]http.HandlerFunc{
		"GET /users/isma": traktBody(`{"username":"Isma","private":false,"name":" Isma ","vip":false,"ids":{"slug":"isma"}}`),
		"GET /users/isma/watched/shows": traktBody(`[
			{"plays":3,"last_watched_at":"2026-11-01T20:00:00.000Z","show":{"title":"Slow Horses","year":2022,"ids":{"trakt":3,"slug":"slow-horses"}}},
			{"plays":9,"last_watched_at":"2026-12-05T20:00:00.000Z","show":{"title":"Dark","year":2017,"ids":{"trakt":2,"slug":"dark"}}},
			{"plays":20,"last_watched_at":"2026-12-01T20:00:00.000Z","show":{"title":"Severance","year":2022,"ids":{"trakt":1,"slug":"severance"}}},
			{"plays":1,"last_watched_at":"2026-10-01T20:00:00.000Z","show":{"title":"Andor","year":2022,"ids":{"trakt":4,"slug":"andor"}}},
			{"plays":1,"last_watched_at":"2026-09-01T20:00:00.000Z","show":{"title":"Gone","year":2001,"ids":{"trakt":5,"slug":"gone"}}}
		]`),
		"GET /shows/1/next_episode": traktBody(`{"season":3,"number":1,"title":"Hello, Ms. Cobel","first_aired":"2026-12-10T02:00:00.000Z","ids":{"trakt":11}}`),
		"GET /shows/2/next_episode": traktStatus(http.StatusNoContent),
		"GET /shows/3/next_episode": traktBody(`{"season":6,"number":2,"title":null,"first_aired":"2026-12-09T08:00:00.000Z","ids":{"trakt":33}}`),
		"GET /shows/4/next_episode": traktBody(`{"season":2,"number":12,"title":"Old","first_aired":"2026-12-01T08:00:00.000Z","ids":{"trakt":44}}`),
		"GET /shows/5/next_episode": traktStatus(http.StatusNotFound),
		"GET /users/isma/history": traktPage(3520, `[
			{"id":3,"watched_at":"2026-12-07T21:30:00.000Z","action":"scrobble","type":"episode",
				"episode":{"season":2,"number":10,"title":"Cold Harbor","ids":{"trakt":9}},
				"show":{"title":"Severance","year":2022,"ids":{"trakt":1,"slug":"severance"}}},
			{"id":2,"watched_at":"2026-12-06T22:00:00.000Z","action":"watch","type":"movie",
				"movie":{"title":"Dune","year":2021,"ids":{"trakt":7,"slug":"dune-2021"}}},
			{"id":1,"watched_at":"2026-12-05T22:00:00.000Z","action":"watch","type":"movie","movie":null}
		]`),
		"GET /users/isma/history/movies":   traktPage(120, `[{"id":2}]`),
		"GET /users/isma/history/episodes": traktPage(3400, `[{"id":3}]`),
		"GET /users/isma/watchlist/movies/added": traktPage(12, `[
			{"rank":1,"id":1,"listed_at":"2026-11-20T10:00:00.000Z","type":"movie","movie":{"title":"Heat","year":1995,"ids":{"trakt":70,"slug":"heat-1995"}}},
			{"rank":2,"id":2,"listed_at":"2026-12-02T10:00:00.000Z","type":"movie","movie":{"title":"Sinners","year":2025,"ids":{"trakt":71,"slug":"sinners-2025"}}}
		]`),
		"GET /users/isma/watchlist/shows/added": traktPage(3, `[
			{"rank":1,"id":3,"listed_at":"2026-11-25T10:00:00.000Z","type":"show","show":{"title":"Shogun","year":2024,"ids":{"trakt":80,"slug":"shogun-2024"}}}
		]`),
		"GET /movies/trending": traktBody(`[{"watchers":90,"movie":{"title":"Wicked","year":2024,"ids":{"trakt":90,"slug":"wicked-2024"}}}]`),
		"GET /shows/trending":  traktBody(`[{"watchers":300,"show":{"title":"The Bear","year":2022,"ids":{"trakt":91,"slug":"the-bear"}}}]`),
	}
}

// newFakeTrakt serves the routes to a request that carries the headers
// Trakt asks for, and a 403 to any other
func newFakeTrakt(t *testing.T, routes map[string]http.HandlerFunc) *Conn {
	t.Helper()
	for route, handler := range routes {
		routes[route] = func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("trakt-api-key") != traktTestClient || r.Header.Get("trakt-api-version") != "2" ||
				r.Header.Get("User-Agent") != traktUserAgent || r.Header.Get("Authorization") != "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			handler(w, r)
		}
	}
	server := fakeApp(t, routes)
	conn := newTestConn(server.URL, models.IntegrationCredentials{APIKey: traktTestClient})
	conn.Options = json.RawMessage(`{"username":"isma"}`)
	return conn
}

var traktEverything = TraktQuery{Upcoming: true, History: true, Watchlist: true, Stats: true, Trending: true, Now: traktTestNow}

func TestTraktOverview(t *testing.T) {
	routes := traktTestRoutes()
	// Trakt answers a profile that is not VIP with zeros; they are not asked for
	routes["GET /users/isma/stats"] = func(w http.ResponseWriter, r *http.Request) {
		t.Error("the statistics of a profile that is not VIP were asked for")
	}
	conn := newFakeTrakt(t, routes)

	report, err := TraktOverview(context.Background(), conn, traktEverything)
	require.NoError(t, err)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	// The episodes by date, without the one that aired last week; the
	// watchlist with the newest first, movies and shows together
	assert.JSONEq(t, `{
		"user":"isma","name":"Isma","vip":false,
		"upcoming":[
			{"show":"Slow Horses","slug":"slow-horses","season":6,"number":2,"airs_at":"2026-12-09T08:00:00Z"},
			{"show":"Severance","slug":"severance","season":3,"number":1,"title":"Hello, Ms. Cobel","airs_at":"2026-12-10T02:00:00Z"}
		],
		"history":[
			{"kind":"episode","title":"Severance","year":2022,"slug":"severance","season":2,"number":10,"episode":"Cold Harbor","watched_at":"2026-12-07T21:30:00.000Z"},
			{"kind":"movie","title":"Dune","year":2021,"slug":"dune-2021","season":0,"number":0,"watched_at":"2026-12-06T22:00:00.000Z"}
		],
		"watchlist":[
			{"kind":"movie","title":"Sinners","year":2025,"slug":"sinners-2025","listed_at":"2026-12-02T10:00:00.000Z"},
			{"kind":"show","title":"Shogun","year":2024,"slug":"shogun-2024","listed_at":"2026-11-25T10:00:00.000Z"},
			{"kind":"movie","title":"Heat","year":1995,"slug":"heat-1995","listed_at":"2026-11-20T10:00:00.000Z"}
		],
		"watchlist_total":15,
		"stats":{"movies":120,"episodes":3400,"shows":5},
		"trending":{
			"shows":[{"title":"The Bear","year":2022,"slug":"the-bear","watchers":300}],
			"movies":[{"title":"Wicked","year":2024,"slug":"wicked-2024","watchers":90}]
		}
	}`, string(encoded))
}

func TestTraktOverview_Parts(t *testing.T) {
	ctx := context.Background()

	// Only what is asked for is read; the rest is null, not an empty list
	conn := newFakeTrakt(t, map[string]http.HandlerFunc{
		"GET /users/isma":         traktTestRoutes()["GET /users/isma"],
		"GET /users/isma/history": traktPage(0, `[]`),
	})
	report, err := TraktOverview(ctx, conn, TraktQuery{History: true, Now: traktTestNow})
	require.NoError(t, err)
	encoded, err := json.Marshal(report)
	require.NoError(t, err)
	assert.JSONEq(t, `{"user":"isma","name":"Isma","vip":false,"upcoming":null,"history":[],"watchlist":null,"watchlist_total":0,"stats":null,"trending":null}`, string(encoded))

	// The statistics alone still need the shows, for their count
	routes := traktTestRoutes()
	for route := range routes {
		if strings.Contains(route, "next_episode") {
			delete(routes, route)
		}
	}
	report, err = TraktOverview(ctx, newFakeTrakt(t, routes), TraktQuery{Stats: true, Now: traktTestNow})
	require.NoError(t, err)
	assert.Equal(t, &TraktStats{Movies: 120, Episodes: 3400, Shows: 5}, report.Stats)
	assert.Nil(t, report.Upcoming)

	// A VIP profile has hours too
	routes = traktTestRoutes()
	routes["GET /users/isma"] = traktBody(`{"username":"isma","private":false,"vip":true,"ids":{"slug":"isma"}}`)
	routes["GET /users/isma/stats"] = traktBody(`{"movies":{"plays":120,"watched":110,"minutes":14000},"episodes":{"plays":3400,"watched":3300,"minutes":150000}}`)
	report, err = TraktOverview(ctx, newFakeTrakt(t, routes), traktEverything)
	require.NoError(t, err)
	assert.True(t, report.VIP)
	assert.Equal(t, &TraktStats{Movies: 120, Episodes: 3400, Shows: 5, Minutes: 164000}, report.Stats)

	// And without them the counts still stand
	routes["GET /users/isma/stats"] = traktStatus(http.StatusInternalServerError)
	report, err = TraktOverview(ctx, newFakeTrakt(t, routes), traktEverything)
	require.NoError(t, err)
	assert.Equal(t, &TraktStats{Movies: 120, Episodes: 3400, Shows: 5}, report.Stats)
	assert.Empty(t, report.Failed)
}

// traktShow is a row of the shows a user watched. A higher number was
// watched later.
func traktShow(id int) string {
	watched := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(id) * time.Minute)
	return fmt.Sprintf(`{"last_watched_at":%q,"show":{"title":"Show %d","year":2020,"ids":{"trakt":%d,"slug":"show-%d"}}}`,
		watched.Format("2006-01-02T15:04:05.000Z"), id, id, id)
}

// traktShowPages serves the shows 1 to count the way Trakt does: a hundred
// a page, with the totals in the headers
func traktShowPages(t *testing.T, count int, requests *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*requests++
		query := r.URL.Query()
		assert.Equal(t, "noseasons", query.Get("extended"))
		assert.Equal(t, "100", query.Get("limit"))
		var page int
		fmt.Sscan(query.Get("page"), &page)
		rows := []string{}
		for id := (page-1)*100 + 1; id <= min(page*100, count); id++ {
			rows = append(rows, traktShow(id))
		}
		w.Header().Set("X-Pagination-Item-Count", fmt.Sprint(count))
		w.Header().Set("X-Pagination-Page-Count", fmt.Sprint((count+99)/100))
		fmt.Fprint(w, "["+strings.Join(rows, ",")+"]")
	}
}

func TestTraktOverview_Limits(t *testing.T) {
	// 205 shows that all air tomorrow, in three pages: the 200 watched last
	// are asked about, a few at a time, and the list is cut to the limit
	var (
		mu               sync.Mutex
		asked            []string
		inFlight, atOnce int
		pages            int
	)
	routes := map[string]http.HandlerFunc{
		"GET /users/isma":                  traktTestRoutes()["GET /users/isma"],
		"GET /users/isma/history/movies":   traktPage(1, `[{"id":1}]`),
		"GET /users/isma/history/episodes": traktPage(2, `[{"id":2}]`),
	}
	for id := 1; id <= 205; id++ {
		routes[fmt.Sprintf("GET /shows/%d/next_episode", id)] = func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			asked = append(asked, r.URL.Path)
			inFlight++
			atOnce = max(atOnce, inFlight)
			mu.Unlock()
			assert.Equal(t, "extended=full", r.URL.RawQuery)
			time.Sleep(2 * time.Millisecond)
			mu.Lock()
			inFlight--
			mu.Unlock()
			// The lower the number, the sooner it airs
			airs := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC).Add(time.Duration(id) * time.Minute)
			fmt.Fprintf(w, `{"season":1,"number":%d,"first_aired":%q}`, id, airs.Format(time.RFC3339))
		}
	}
	routes["GET /users/isma/watched/shows"] = traktShowPages(t, 205, &pages)
	conn := newFakeTrakt(t, routes)

	report, err := TraktOverview(context.Background(), conn, TraktQuery{Upcoming: true, Stats: true, Limit: 3, Now: traktTestNow})
	require.NoError(t, err)
	assert.Equal(t, 3, pages)
	// Every show counts, asked about or not
	assert.Equal(t, 205, report.Stats.Shows)
	assert.Len(t, asked, traktMaxFollowed)
	assert.NotContains(t, asked, "/shows/5/next_episode")
	assert.Contains(t, asked, "/shows/6/next_episode")
	assert.Contains(t, asked, "/shows/205/next_episode")
	assert.LessOrEqual(t, atOnce, traktParallel)
	require.Len(t, report.Upcoming, 3)
	assert.Equal(t, []string{"Show 6", "Show 7", "Show 8"}, []string{report.Upcoming[0].Show, report.Upcoming[1].Show, report.Upcoming[2].Show})

	for _, limit := range []int{-1, 2, 16} {
		_, err = TraktOverview(context.Background(), conn, TraktQuery{Upcoming: true, Limit: limit})
		assert.EqualError(t, err, "a list has 3 to 15 rows")
	}
}

func TestTraktOverview_ShowPages(t *testing.T) {
	ctx := context.Background()
	count := func(handler func(page int, w http.ResponseWriter)) (int, int) {
		requests := 0
		conn := newFakeTrakt(t, map[string]http.HandlerFunc{
			"GET /users/isma":                  traktTestRoutes()["GET /users/isma"],
			"GET /users/isma/history/movies":   traktPage(1, `[{"id":1}]`),
			"GET /users/isma/history/episodes": traktPage(2, `[{"id":2}]`),
			"GET /users/isma/watched/shows": func(w http.ResponseWriter, r *http.Request) {
				requests++
				var page int
				fmt.Sscan(r.URL.Query().Get("page"), &page)
				handler(page, w)
			},
		})
		report, err := TraktOverview(ctx, conn, TraktQuery{Stats: true, Now: traktTestNow})
		require.NoError(t, err)
		return report.Stats.Shows, requests
	}
	rows := func(from, to int) string {
		list := []string{}
		for id := from; id <= to; id++ {
			list = append(list, traktShow(id))
		}
		return "[" + strings.Join(list, ",") + "]"
	}

	// Without the headers, a page that is not full is the last
	shows, requests := count(func(page int, w http.ResponseWriter) {
		if page == 1 {
			fmt.Fprint(w, rows(1, 100))
		} else {
			fmt.Fprint(w, rows(101, 106))
		}
	})
	assert.Equal(t, 106, shows)
	assert.Equal(t, 2, requests)

	// A server that ignores the page answers the same hundred again: that
	// is the end, not a hundred more
	shows, requests = count(func(page int, w http.ResponseWriter) { fmt.Fprint(w, rows(1, 100)) })
	assert.Equal(t, 100, shows)
	assert.Equal(t, 2, requests)

	// And one that only gives the total is believed about it
	shows, requests = count(func(page int, w http.ResponseWriter) {
		w.Header().Set("X-Pagination-Item-Count", "106")
		w.Header().Set("X-Pagination-Page-Count", "1")
		fmt.Fprint(w, rows(1, 100))
	})
	assert.Equal(t, 106, shows)
	assert.Equal(t, 1, requests)

	// The reading stops at ten pages whatever the headers say
	shows, requests = count(func(page int, w http.ResponseWriter) {
		w.Header().Set("X-Pagination-Page-Count", "50")
		fmt.Fprint(w, rows((page-1)*100+1, page*100))
	})
	assert.Equal(t, 1000, shows)
	assert.Equal(t, traktMaxShowsPages, requests)
}

func TestTraktOverview_RemembersNextEpisodes(t *testing.T) {
	// Three shows: one airs in two hours, one has ended and one airs in three days
	var (
		mu    sync.Mutex
		asked = map[int]int{}
		fail  bool
	)
	start := traktTestNow
	airs := map[int]time.Time{1: start.Add(2 * time.Hour), 3: start.Add(72 * time.Hour)}
	routes := map[string]http.HandlerFunc{
		"GET /users/isma":               traktTestRoutes()["GET /users/isma"],
		"GET /users/isma/watched/shows": traktBody("[" + traktShow(1) + "," + traktShow(2) + "," + traktShow(3) + "]"),
	}
	for id := 1; id <= 3; id++ {
		routes[fmt.Sprintf("GET /shows/%d/next_episode", id)] = func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			asked[id]++
			at, scheduled := airs[id]
			failing := fail && id == 3
			mu.Unlock()
			switch {
			case failing:
				w.WriteHeader(http.StatusBadGateway)
			case !scheduled:
				w.WriteHeader(http.StatusNoContent)
			default:
				fmt.Fprintf(w, `{"season":1,"number":%d,"first_aired":%q}`, id, at.Format(time.RFC3339))
			}
		}
	}
	conn := newFakeTrakt(t, routes)
	read := func(after time.Duration) ([]string, error) {
		report, err := TraktOverview(context.Background(), conn, TraktQuery{Upcoming: true, History: false, Now: start.Add(after)})
		if err != nil {
			return nil, err
		}
		shows := []string{}
		for _, episode := range report.Upcoming {
			shows = append(shows, episode.Show)
		}
		return shows, nil
	}
	times := func() []int {
		mu.Lock()
		defer mu.Unlock()
		return []int{asked[1], asked[2], asked[3]}
	}

	shows, err := read(0)
	require.NoError(t, err)
	assert.Equal(t, []string{"Show 1", "Show 3"}, shows)
	assert.Equal(t, []int{1, 1, 1}, times())

	// An hour later nothing is asked again, and the answer is the same
	shows, err = read(time.Hour)
	require.NoError(t, err)
	assert.Equal(t, []string{"Show 1", "Show 3"}, shows)
	assert.Equal(t, []int{1, 1, 1}, times())

	// Once an episode has aired its show is asked for the one after
	mu.Lock()
	airs[1] = start.Add(170 * time.Hour)
	mu.Unlock()
	shows, err = read(150 * time.Minute)
	require.NoError(t, err)
	assert.Equal(t, []string{"Show 3", "Show 1"}, shows)
	assert.Equal(t, []int{2, 1, 1}, times())

	// After half a day the rest are asked again, the ended one too. An
	// answer that fails is not remembered: the next read asks only for it.
	mu.Lock()
	fail = true
	mu.Unlock()
	_, err = read(13 * time.Hour)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/shows/3/next_episode returned status 502")
	assert.Equal(t, []int{2, 2, 2}, times())
	mu.Lock()
	fail = false
	mu.Unlock()
	shows, err = read(13 * time.Hour)
	require.NoError(t, err)
	assert.Equal(t, []string{"Show 3", "Show 1"}, shows)
	assert.Equal(t, []int{2, 2, 3}, times())

	// Without a place to remember, every read asks
	conn.State = nil
	_, err = read(13 * time.Hour)
	require.NoError(t, err)
	assert.Equal(t, []int{3, 3, 4}, times())
}

func TestTraktOverview_Requests(t *testing.T) {
	// What is sent: pages are asked for by number, the watchlist newest first
	routes := traktTestRoutes()
	check := func(route, query string) {
		next := routes[route]
		routes[route] = func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, query, r.URL.RawQuery, route)
			next(w, r)
		}
	}
	check("GET /users/isma", "extended=vip")
	check("GET /users/isma/history", "page=1&limit=4")
	check("GET /users/isma/history/movies", "page=1&limit=1")
	check("GET /users/isma/history/episodes", "page=1&limit=1")
	check("GET /users/isma/watchlist/movies/added", "sort_how=desc&page=1&limit=250")
	check("GET /users/isma/watchlist/shows/added", "sort_how=desc&page=1&limit=250")
	check("GET /movies/trending", "page=1&limit=4")
	check("GET /shows/trending", "page=1&limit=4")
	query := traktEverything
	query.Limit = 4
	_, err := TraktOverview(context.Background(), newFakeTrakt(t, routes), query)
	require.NoError(t, err)
}

func TestTraktOverview_Failures(t *testing.T) {
	ctx := context.Background()

	// A part that fails is named and the rest still comes
	routes := traktTestRoutes()
	routes["GET /shows/trending"] = traktStatus(http.StatusInternalServerError)
	routes["GET /shows/3/next_episode"] = traktStatus(http.StatusBadGateway)
	routes["GET /users/isma/history/movies"] = traktBody(`[]`) // no total
	report, err := TraktOverview(ctx, newFakeTrakt(t, routes), traktEverything)
	require.NoError(t, err)
	assert.Equal(t, []string{"upcoming", "stats", "trending"}, report.Failed)
	// Half a list of episodes would pass for all of it
	assert.Nil(t, report.Upcoming)
	assert.Nil(t, report.Stats)
	assert.Nil(t, report.Trending)
	assert.Len(t, report.History, 2)
	assert.Equal(t, 15, report.WatchlistTotal)

	// The shows failing takes the episodes and the statistics with it
	routes = traktTestRoutes()
	routes["GET /users/isma/watched/shows"] = traktStatus(http.StatusInternalServerError)
	report, err = TraktOverview(ctx, newFakeTrakt(t, routes), traktEverything)
	require.NoError(t, err)
	assert.Equal(t, []string{"upcoming", "stats"}, report.Failed)

	// Everything failing is the error of the report
	routes = traktTestRoutes()
	for route := range routes {
		if route != "GET /users/isma" {
			routes[route] = func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Retry-After", "30")
				w.WriteHeader(http.StatusTooManyRequests)
			}
		}
	}
	_, err = TraktOverview(ctx, newFakeTrakt(t, routes), traktEverything)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "returned status 429: Trakt's rate limit was reached; it asks to wait 30 seconds")
}

func TestTraktOverview_Profile(t *testing.T) {
	ctx := context.Background()
	overview := func(conn *Conn) error {
		_, err := TraktOverview(ctx, conn, traktEverything)
		return err
	}

	// A private profile says so, whichever way Trakt tells
	conn := newFakeTrakt(t, map[string]http.HandlerFunc{
		"GET /users/isma": traktBody(`{"username":"isma","private":true,"ids":{"slug":"isma"}}`),
	})
	assert.EqualError(t, overview(conn), `the profile of "isma" is private; make it public in Trakt (Settings, Privacy)`)

	conn = newFakeTrakt(t, map[string]http.HandlerFunc{"GET /users/isma": traktStatus(http.StatusUnauthorized)})
	err := overview(conn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/users/isma returned status 401: Trakt asks for a sign-in")
	assert.False(t, strings.Contains(err.Error(), "rejected"), "a private profile is not a wrong key")

	conn = newFakeTrakt(t, map[string]http.HandlerFunc{"GET /users/isma": traktStatus(http.StatusNotFound)})
	assert.EqualError(t, overview(conn), `Trakt has no user "isma"`)

	// A Client ID Trakt does not know is a 403
	conn = newFakeTrakt(t, map[string]http.HandlerFunc{"GET /users/isma": traktBody(`{}`)})
	conn.Creds.APIKey = "wrong"
	err = overview(conn)
	assert.ErrorIs(t, err, errRejected)
	assert.Contains(t, err.Error(), "/users/isma returned status 403")
	assert.NotContains(t, err.Error(), "wrong")

	// The username is needed, and "me" is nobody without a sign-in
	conn = newFakeTrakt(t, map[string]http.HandlerFunc{})
	conn.Options = json.RawMessage(`{}`)
	assert.EqualError(t, overview(conn), "the integration has no Trakt username")
	conn.Options = json.RawMessage(`{"username":"Me"}`)
	assert.EqualError(t, overview(conn), `"me" needs a sign-in; write the username of the profile`)

	// A name with a dot or a space reaches Trakt as one path segment
	conn = newFakeTrakt(t, map[string]http.HandlerFunc{
		"GET /users/a b": traktBody(`{"username":"a b","private":true,"ids":{"slug":"a-b"}}`),
	})
	conn.Options = json.RawMessage(`{"username":"a b"}`)
	assert.EqualError(t, overview(conn), `the profile of "a b" is private; make it public in Trakt (Settings, Privacy)`)
}

func TestTrakt(t *testing.T) {
	impl := registered(t, "trakt")
	meta := impl.Meta()
	assert.True(t, meta.ReadOnly)
	assert.Equal(t, []string{models.IntegrationAuthAPIKey}, meta.AuthTypes)
	// The first read is a request a show, of the 500 Trakt allows every five minutes
	assert.Equal(t, 3600, meta.DefaultRefreshSeconds)
	assert.Equal(t, 900, meta.MinRefreshSeconds)
	require.Len(t, meta.Options, 1)
	username := meta.Options[0]
	assert.True(t, username.Required)
	assert.True(t, username.Matches("isma.tron_1-x"))
	assert.False(t, username.Matches("isma/tron"))
	assert.False(t, username.Matches("a b"))

	ctx := context.Background()
	conn := newFakeTrakt(t, map[string]http.HandlerFunc{
		"GET /users/isma":                        traktTestRoutes()["GET /users/isma"],
		"GET /users/isma/history":                traktPage(3520, `[{"id":3}]`),
		"GET /users/isma/watchlist/movies/added": traktPage(12, `[{"id":1}]`),
		"GET /users/isma/watchlist/shows/added":  traktPage(3, `[{"id":3}]`),
	})
	require.NoError(t, impl.Test(ctx, conn))
	payload, err := impl.Fetch(ctx, conn)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"watchlist": 15, "plays": "3.52K"}, payload.KPIs)

	// The test fails the way the widget would
	conn = newFakeTrakt(t, map[string]http.HandlerFunc{
		"GET /users/isma":         traktTestRoutes()["GET /users/isma"],
		"GET /users/isma/history": traktStatus(http.StatusUnauthorized),
	})
	err = impl.Test(ctx, conn)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "/users/isma/history returned status 401")
	_, err = impl.Fetch(ctx, conn)
	assert.Error(t, err)

	conn.Options = json.RawMessage(`{}`)
	assert.EqualError(t, impl.Test(ctx, conn), "the integration has no Trakt username")
	_, err = impl.Fetch(ctx, conn)
	assert.EqualError(t, err, "the integration has no Trakt username")
}
