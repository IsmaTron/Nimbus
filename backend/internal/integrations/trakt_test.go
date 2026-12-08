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

func TestTraktOverview_Limits(t *testing.T) {
	// Thirty shows that all air tomorrow: the twenty watched last are asked
	// about, a few at a time, and the list is cut to the limit
	var (
		mu               sync.Mutex
		asked            []string
		inFlight, atOnce int
	)
	routes := map[string]http.HandlerFunc{"GET /users/isma": traktTestRoutes()["GET /users/isma"]}
	shows := make([]string, 0, 30)
	for id := 1; id <= 30; id++ {
		shows = append(shows, fmt.Sprintf(`{"last_watched_at":"2026-11-%02dT20:00:00.000Z","show":{"title":"Show %d","year":2020,"ids":{"trakt":%d,"slug":"show-%d"}}}`, id, id, id, id))
		routes[fmt.Sprintf("GET /shows/%d/next_episode", id)] = func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			asked = append(asked, r.URL.Path)
			inFlight++
			atOnce = max(atOnce, inFlight)
			mu.Unlock()
			assert.Equal(t, "extended=full", r.URL.RawQuery)
			time.Sleep(5 * time.Millisecond)
			mu.Lock()
			inFlight--
			mu.Unlock()
			fmt.Fprintf(w, `{"season":1,"number":%d,"first_aired":"2026-12-09T%02d:00:00.000Z"}`, id, id%24)
		}
	}
	routes["GET /users/isma/watched/shows"] = func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "extended=noseasons", r.URL.RawQuery)
		fmt.Fprint(w, "["+strings.Join(shows, ",")+"]")
	}
	conn := newFakeTrakt(t, routes)

	report, err := TraktOverview(context.Background(), conn, TraktQuery{Upcoming: true, Limit: 3, Now: traktTestNow})
	require.NoError(t, err)
	assert.Len(t, asked, traktMaxFollowed)
	assert.NotContains(t, asked, "/shows/10/next_episode")
	assert.Contains(t, asked, "/shows/11/next_episode")
	assert.LessOrEqual(t, atOnce, traktParallel)
	require.Len(t, report.Upcoming, 3)
	// Show 24 airs at 00:00, 25 at 01:00 and 26 at 02:00
	assert.Equal(t, []string{"Show 24", "Show 25", "Show 26"}, []string{report.Upcoming[0].Show, report.Upcoming[1].Show, report.Upcoming[2].Show})

	for _, limit := range []int{-1, 2, 16} {
		_, err = TraktOverview(context.Background(), conn, TraktQuery{Upcoming: true, Limit: limit})
		assert.EqualError(t, err, "a list has 3 to 15 rows")
	}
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
	// Up to thirty requests a read, of the 500 Trakt allows every five minutes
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
