package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nimbus/backend/internal/models"
)

// Personal fork (docs/PERSONAL.md): trakt reads a public Trakt profile over
// the Trakt API with the Client ID of an API app and nothing else: what the
// user watched last, their watchlist, the next episode of the shows they
// follow and what is trending. It never signs in, so it sees what anybody
// sees on the profile page, and a private profile is an error it explains.
type trakt struct{}

func init() { Register(trakt{}) }

func (trakt) Kind() string { return "trakt" }

const (
	traktVersion = "2"
	// Trakt asks every app to name itself
	traktUserAgent  = "Nimbus/1.0 (self-hosted dashboard)"
	traktOptionUser = "username"

	// Rows of each list of a report
	TraktDefaultLimit = 6
	TraktMinLimit     = 3
	TraktMaxLimit     = 15
	// Shows whose next episode is asked for: the ones watched last
	traktMaxFollowed = 200
	// The shows a user watched come in pages
	traktShowsPage     = 100
	traktMaxShowsPages = 10
	// How long the answer about a show's next episode is kept. A show that
	// has ended answers the same for years, and one request a show every
	// read would be a hundred an hour.
	traktNextKeep = 12 * time.Hour
	// The newest of a watchlist are picked out of this many of each kind
	traktMaxListed = 250
	// Requests in flight at once; Trakt allows 500 every five minutes
	traktParallel = 6
	// An episode that aired within the last day still counts as coming
	traktAiredGrace = 24 * time.Hour
)

func (trakt) Meta() Meta {
	return Meta{
		Name:        "Trakt",
		Icon:        "trakt",
		DefaultPort: 443,
		AuthTypes:   []string{models.IntegrationAuthAPIKey},
		KPIs: []KPI{
			{Key: "watchlist", Label: "Watchlist"},
			{Key: "plays", Label: "Plays"},
		},
		Options: []Option{{
			Key:         traktOptionUser,
			Label:       "Username",
			Help:        "The name in the address of the profile: trakt.tv/users/NAME. The profile has to be public.",
			Placeholder: "sean",
			Required:    true,
			MaxLength:   60,
			Pattern:     `[A-Za-z0-9_.\-]+`,
		}},
		URLHint:  "https://api.trakt.tv",
		Hint:     "The Client ID of a Trakt API app (trakt.tv, Settings, Your API Apps). It reads a public profile and never signs in.",
		ReadOnly: true,
		// The first read is a request a show and what somebody watched does
		// not change by the minute
		DefaultRefreshSeconds: 3600,
		MinRefreshSeconds:     900,
	}
}

var (
	// errTraktEmpty is a 204: the request was fine and there is nothing
	errTraktEmpty = errors.New("trakt has nothing to return")
	// errTraktMissing is a 404: no such user, show or movie
	errTraktMissing = errors.New("trakt does not know it")
)

// traktGet GETs path and decodes the JSON answer into v. It returns the
// total of a paginated list, -1 when Trakt does not give one.
func traktGet(ctx context.Context, conn *Conn, path string, v any) (int, error) {
	total, _, err := traktGetPage(ctx, conn, path, v)
	return total, err
}

// traktGetPage is traktGet with the number of pages the list has too, -1
// when Trakt does not say. Trakt tells a Client ID it does not know (403)
// from data that needs a sign-in (401), and the error keeps that difference:
// the second is a private profile, not a wrong key.
func traktGetPage(ctx context.Context, conn *Conn, path string, v any) (total, pages int, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, conn.BaseURL+path, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", traktUserAgent)
	req.Header.Set("trakt-api-key", conn.Creds.APIKey)
	req.Header.Set("trakt-api-version", traktVersion)

	resp, err := conn.Client.Do(req)
	if err != nil {
		return 0, 0, transportError(ctx, path, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent:
		return 0, 0, errTraktEmpty
	case http.StatusUnauthorized:
		return 0, 0, fmt.Errorf("%s returned status 401: Trakt asks for a sign-in, which this integration does not do. The profile is private; make it public in Trakt (Settings, Privacy)", pathOnly(path))
	case http.StatusForbidden:
		return 0, 0, fmt.Errorf("%w: %s returned status 403, which Trakt gives to a Client ID it does not know or an app it has not approved", errRejected, pathOnly(path))
	case http.StatusNotFound:
		return 0, 0, fmt.Errorf("%w: %s returned status 404", errTraktMissing, pathOnly(path))
	case http.StatusTooManyRequests:
		wait := ""
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && seconds > 0 {
			wait = fmt.Sprintf("; it asks to wait %d seconds", seconds)
		}
		return 0, 0, fmt.Errorf("%s returned status 429: Trakt's rate limit was reached%s", pathOnly(path), wait)
	default:
		return 0, 0, fmt.Errorf("%s returned status %d", pathOnly(path), resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(v); err != nil {
		if isTimeout(ctx, err) {
			return 0, 0, fmt.Errorf("%s took too long to answer", pathOnly(path))
		}
		return 0, 0, fmt.Errorf("%s returned an unexpected response", pathOnly(path))
	}
	header := func(name string) int {
		value, err := strconv.Atoi(resp.Header.Get(name))
		if err != nil || value < 0 {
			return -1
		}
		return value
	}
	return header("X-Pagination-Item-Count"), header("X-Pagination-Page-Count"), nil
}

// TraktEpisode is the next episode of a show the user follows
type TraktEpisode struct {
	Show   string `json:"show"`
	Slug   string `json:"slug"`
	Season int    `json:"season"`
	Number int    `json:"number"`
	Title  string `json:"title,omitempty"`
	// AirsAt is in UTC, as Trakt gives every date
	AirsAt string `json:"airs_at"`
	// Poster is the file of the poster, when posters were asked for and
	// there is one: see TraktPosterDir
	Poster string `json:"poster,omitempty"`
	// id is the Trakt ID of the movie or the show, to find its poster
	id int
}

// TraktPlay is something the user watched. For an episode, Title, Year and
// Slug are the show's, and Episode is the episode's own title.
type TraktPlay struct {
	Kind      string `json:"kind"` // movie or episode
	Title     string `json:"title"`
	Year      int    `json:"year,omitempty"`
	Slug      string `json:"slug"`
	Season    int    `json:"season"`
	Number    int    `json:"number"`
	Episode   string `json:"episode,omitempty"`
	WatchedAt string `json:"watched_at"`
	// Poster is the file of the poster, when posters were asked for and
	// there is one: see TraktPosterDir
	Poster string `json:"poster,omitempty"`
	// id is the Trakt ID of the movie or the show, to find its poster
	id int
}

// TraktListed is a movie or a show of the watchlist
type TraktListed struct {
	Kind     string `json:"kind"` // movie or show
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Slug     string `json:"slug"`
	ListedAt string `json:"listed_at"`
	// Poster is the file of the poster, when posters were asked for and
	// there is one: see TraktPosterDir
	Poster string `json:"poster,omitempty"`
	// id is the Trakt ID of the movie or the show, to find its poster
	id int
}

// TraktTrend is a title with the people watching it right now
type TraktTrend struct {
	Title    string `json:"title"`
	Year     int    `json:"year,omitempty"`
	Slug     string `json:"slug"`
	Watchers int    `json:"watchers"`
	// Poster is the file of the poster, when posters were asked for and
	// there is one: see TraktPosterDir
	Poster string `json:"poster,omitempty"`
	// id is the Trakt ID of the movie or the show, to find its poster
	id int
}

// TraktTrending is what the whole of Trakt watched most in the last day
type TraktTrending struct {
	Shows  []TraktTrend `json:"shows"`
	Movies []TraktTrend `json:"movies"`
}

// TraktStats are the user's totals. Movies and Episodes count plays, so a
// film seen twice is two. Trakt's own statistics are for VIP accounts only:
// Minutes comes from them and is 0 for everybody else.
type TraktStats struct {
	Movies   int   `json:"movies"`
	Episodes int   `json:"episodes"`
	Shows    int   `json:"shows"`
	Minutes  int64 `json:"minutes,omitempty"`
}

// TraktReport is a profile at a glance. A part that was not asked for, or
// that failed and is named in Failed, is null; one with nothing in it is an
// empty list.
type TraktReport struct {
	User string `json:"user"`
	Name string `json:"name,omitempty"`
	VIP  bool   `json:"vip"`

	Upcoming  []TraktEpisode `json:"upcoming"`
	History   []TraktPlay    `json:"history"`
	Watchlist []TraktListed  `json:"watchlist"`
	// WatchlistTotal counts the whole watchlist, not the rows returned
	WatchlistTotal int            `json:"watchlist_total"`
	Stats          *TraktStats    `json:"stats"`
	Trending       *TraktTrending `json:"trending"`

	Failed []string `json:"failed,omitempty"`
}

// TraktQuery says which parts of the report to read
type TraktQuery struct {
	Upcoming, History, Watchlist, Stats, Trending bool
	// Posters adds the poster of every title, kept on this server
	Posters bool
	// Limit is the rows of each list, 3 to 15; 0 means 6
	Limit int
	// Now is the moment the report is made; the zero value means now
	Now time.Time
}

// traktReader sends the requests of one report, a few at a time
type traktReader struct {
	ctx   context.Context
	conn  *Conn
	user  string
	slots chan struct{}
}

func (t *traktReader) get(path string, v any) (int, error) {
	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	case <-t.ctx.Done():
		return 0, fmt.Errorf("%s took too long to answer", pathOnly(path))
	}
	return traktGet(t.ctx, t.conn, path, v)
}

// userPath is a path under the user's profile
func (t *traktReader) userPath(rest string) string {
	return "/users/" + url.PathEscape(t.user) + rest
}

type traktIDs struct {
	Trakt int    `json:"trakt"`
	Slug  string `json:"slug"`
}

type traktTitle struct {
	Title string   `json:"title"`
	Year  int      `json:"year"`
	IDs   traktIDs `json:"ids"`
}

type traktProfile struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Private  bool   `json:"private"`
	VIP      bool   `json:"vip"`
	IDs      struct {
		Slug string `json:"slug"`
	} `json:"ids"`
}

// traktUser is the username of the integration, or an error that says
// where to set it
func traktUser(conn *Conn) (string, error) {
	user := strings.TrimSpace(conn.Option(traktOptionUser))
	if user == "" {
		return "", errors.New("the integration has no Trakt username")
	}
	// "me" is whoever signed in, and nobody does
	if strings.EqualFold(user, "me") {
		return "", errors.New(`"me" needs a sign-in; write the username of the profile`)
	}
	return user, nil
}

// profile reads the user and refuses a private one, whose lists Trakt would
// answer with a 401 each
func (t *traktReader) profile() (*traktProfile, error) {
	var profile traktProfile
	if _, err := t.get(t.userPath("?extended=vip"), &profile); err != nil {
		if errors.Is(err, errTraktMissing) {
			return nil, fmt.Errorf("Trakt has no user %q", t.user)
		}
		return nil, err
	}
	if profile.Private {
		return nil, fmt.Errorf("the profile of %q is private; make it public in Trakt (Settings, Privacy)", t.user)
	}
	return &profile, nil
}

// TraktOverview reads the report. The profile must answer; a part that
// fails is named in Failed and the rest still comes.
func TraktOverview(ctx context.Context, conn *Conn, query TraktQuery) (*TraktReport, error) {
	limit := query.Limit
	if limit == 0 {
		limit = TraktDefaultLimit
	}
	if limit < TraktMinLimit || limit > TraktMaxLimit {
		return nil, fmt.Errorf("a list has %d to %d rows", TraktMinLimit, TraktMaxLimit)
	}
	now := query.Now
	if now.IsZero() {
		now = time.Now()
	}
	user, err := traktUser(conn)
	if err != nil {
		return nil, err
	}
	reader := &traktReader{ctx: ctx, conn: conn, user: user, slots: make(chan struct{}, traktParallel)}
	profile, err := reader.profile()
	if err != nil {
		return nil, err
	}
	report := &TraktReport{User: profile.IDs.Slug, Name: clip(strings.TrimSpace(profile.Name), 80), VIP: profile.VIP}
	if report.User == "" {
		report.User = user
	}

	var (
		watchedErr, upcomingErr, playsErr     error
		historyErr, watchlistErr, trendingErr error
		shows                                 int
		plays                                 *TraktStats
	)
	run := parallel{}
	// The shows the user watched give both the episodes to come and one of
	// the totals
	if query.Upcoming || query.Stats {
		run.do(func() {
			watched, count, err := reader.watchedShows()
			if err != nil {
				watchedErr = err
				return
			}
			shows = count
			if query.Upcoming {
				report.Upcoming, upcomingErr = reader.upcoming(watched, limit, now)
			}
		})
	}
	if query.Stats {
		run.do(func() { plays, playsErr = reader.plays(profile.VIP) })
	}
	if query.History {
		run.do(func() { report.History, historyErr = reader.history(limit) })
	}
	if query.Watchlist {
		run.do(func() { report.Watchlist, report.WatchlistTotal, watchlistErr = reader.watchlist(limit) })
	}
	if query.Trending {
		run.do(func() { report.Trending, trendingErr = reader.trending(limit) })
	}
	if err := run.wait(); err != nil {
		return nil, err
	}

	if upcomingErr == nil {
		upcomingErr = watchedErr
	}
	statsErr := playsErr
	if statsErr == nil {
		statsErr = watchedErr
	}
	if query.Stats && statsErr == nil {
		plays.Shows = shows
		report.Stats = plays
	}
	var first error
	asked := 0
	for _, part := range []struct {
		name  string
		asked bool
		err   error
	}{
		{"upcoming", query.Upcoming, upcomingErr},
		{"history", query.History, historyErr},
		{"watchlist", query.Watchlist, watchlistErr},
		{"stats", query.Stats, statsErr},
		{"trending", query.Trending, trendingErr},
	} {
		if !part.asked {
			continue
		}
		asked++
		if part.err != nil {
			report.Failed = append(report.Failed, part.name)
			if first == nil {
				first = part.err
			}
		}
	}
	// Every part failing is one problem (the key, the limit, the network),
	// and it is clearer as the error of the widget than as five notes
	if asked > 0 && len(report.Failed) == asked {
		return nil, first
	}
	if query.Posters {
		reader.posters(report, now)
	}
	return report, nil
}

type traktWatched struct {
	LastWatchedAt string     `json:"last_watched_at"`
	Show          traktTitle `json:"show"`
}

// watchedShows are the shows the user has seen an episode of, the one
// watched last first, and how many there are. Trakt gives them a hundred at
// a time; whether it says how many pages there are or not, the reading stops
// when a page brings nothing new.
func (t *traktReader) watchedShows() ([]traktWatched, int, error) {
	var (
		watched []traktWatched
		seen    = map[int]bool{}
		count   = -1
	)
	for page := 1; page <= traktMaxShowsPages; page++ {
		var batch []traktWatched
		path := t.userPath(fmt.Sprintf("/watched/shows?extended=noseasons&page=%d&limit=%d", page, traktShowsPage))
		select {
		case t.slots <- struct{}{}:
		case <-t.ctx.Done():
			return nil, 0, fmt.Errorf("%s took too long to answer", pathOnly(path))
		}
		total, pages, err := traktGetPage(t.ctx, t.conn, path, &batch)
		<-t.slots
		if err != nil {
			return nil, 0, err
		}
		count = max(count, total)
		fresh := 0
		for _, entry := range batch {
			if id := entry.Show.IDs.Trakt; id != 0 && !seen[id] {
				seen[id] = true
				watched = append(watched, entry)
				fresh++
			}
		}
		if fresh == 0 || page == pages || (pages < 0 && len(batch) < traktShowsPage) {
			break
		}
	}
	// Trakt's dates are all UTC in one format, so they sort as text
	sort.SliceStable(watched, func(i, j int) bool { return watched[i].LastWatchedAt > watched[j].LastWatchedAt })
	return watched, max(count, len(watched)), nil
}

// traktNext is what Trakt said about the next episode of a show, kept until
// Until. None is a show with nothing scheduled.
type traktNext struct {
	Until      time.Time `json:"until"`
	None       bool      `json:"none,omitempty"`
	Season     int       `json:"season"`
	Number     int       `json:"number"`
	Title      string    `json:"title"`
	FirstAired string    `json:"first_aired"`
}

// nextEpisode is the next episode of a show, nil when nothing is scheduled.
// The answer is remembered for half a day, or until the episode airs if that
// is sooner: that is when the next one takes its place.
func (t *traktReader) nextEpisode(show int, now time.Time) (*traktNext, error) {
	key := "trakt-next:" + strconv.Itoa(show)
	if t.conn.State != nil {
		if stored, ok := t.conn.State.Get(key); ok {
			var kept traktNext
			if json.Unmarshal([]byte(stored), &kept) == nil && now.Before(kept.Until) {
				if kept.None {
					return nil, nil
				}
				return &kept, nil
			}
		}
	}
	next := traktNext{Until: now.Add(traktNextKeep)}
	_, err := t.get(fmt.Sprintf("/shows/%d/next_episode?extended=full", show), &next)
	switch {
	case err == nil:
		if at, err := time.Parse(time.RFC3339, next.FirstAired); err == nil && at.After(now) && at.Before(next.Until) {
			next.Until = at
		}
	case errors.Is(err, errTraktEmpty), errors.Is(err, errTraktMissing):
		next.None = true
	default:
		return nil, err
	}
	if t.conn.State != nil {
		if encoded, err := json.Marshal(next); err == nil {
			t.conn.State.Set(key, string(encoded))
		}
	}
	if next.None {
		return nil, nil
	}
	return &next, nil
}

// upcoming is the next episode of every show the user watched, the soonest
// first. A show that has ended or has nothing scheduled answers with a 204.
// The signed-in calendar would give this in one request; without a sign-in
// it is one request a show, which is why the answers are remembered.
func (t *traktReader) upcoming(watched []traktWatched, limit int, now time.Time) ([]TraktEpisode, error) {
	if len(watched) > traktMaxFollowed {
		watched = watched[:traktMaxFollowed]
	}
	episodes := make([]*traktNext, len(watched))
	errs := make([]error, len(watched))
	run := parallel{}
	for i, entry := range watched {
		run.do(func() { episodes[i], errs[i] = t.nextEpisode(entry.Show.IDs.Trakt, now) })
	}
	if err := run.wait(); err != nil {
		return nil, err
	}
	// A list with shows missing would pass for the whole truth
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	type dated struct {
		at time.Time
		TraktEpisode
	}
	coming := make([]dated, 0, len(watched))
	for i, episode := range episodes {
		if episode == nil {
			continue
		}
		at, err := time.Parse(time.RFC3339, episode.FirstAired)
		if err != nil || at.Before(now.Add(-traktAiredGrace)) {
			continue
		}
		show := watched[i].Show
		coming = append(coming, dated{at, TraktEpisode{
			Show:   clip(show.Title, 120),
			Slug:   show.IDs.Slug,
			id:     show.IDs.Trakt,
			Season: episode.Season,
			Number: episode.Number,
			Title:  clip(episode.Title, 120),
			AirsAt: at.UTC().Format(time.RFC3339),
		}})
	}
	sort.SliceStable(coming, func(i, j int) bool { return coming[i].at.Before(coming[j].at) })
	if len(coming) > limit {
		coming = coming[:limit]
	}
	out := make([]TraktEpisode, len(coming))
	for i, episode := range coming {
		out[i] = episode.TraktEpisode
	}
	return out, nil
}

// plays counts what the user watched from the totals of their history, which
// anybody can read. The hours are in Trakt's statistics, which it keeps for
// VIP accounts: for the rest it answers zeros, so they are not asked.
func (t *traktReader) plays(vip bool) (*TraktStats, error) {
	var (
		stats                 TraktStats
		moviesErr, episodeErr error
		minutes               int64
	)
	count := func(kind string, into *int) error {
		var page []json.RawMessage
		total, err := t.get(t.userPath("/history/"+kind+"?page=1&limit=1"), &page)
		if err != nil {
			return err
		}
		if total < 0 {
			return fmt.Errorf("%s did not say how many there are", t.userPath("/history/"+kind))
		}
		*into = total
		return nil
	}
	run := parallel{}
	run.do(func() { moviesErr = count("movies", &stats.Movies) })
	run.do(func() { episodeErr = count("episodes", &stats.Episodes) })
	if vip {
		run.do(func() {
			var reply struct {
				Movies struct {
					Minutes int64 `json:"minutes"`
				} `json:"movies"`
				Episodes struct {
					Minutes int64 `json:"minutes"`
				} `json:"episodes"`
			}
			// The hours are an extra: without them the counts still stand
			if _, err := t.get(t.userPath("/stats"), &reply); err == nil {
				minutes = reply.Movies.Minutes + reply.Episodes.Minutes
			}
		})
	}
	if err := run.wait(); err != nil {
		return nil, err
	}
	if moviesErr != nil {
		return nil, moviesErr
	}
	if episodeErr != nil {
		return nil, episodeErr
	}
	if minutes > 0 {
		stats.Minutes = minutes
	}
	return &stats, nil
}

// history is what the user watched last, newest first
func (t *traktReader) history(limit int) ([]TraktPlay, error) {
	var items []struct {
		WatchedAt string      `json:"watched_at"`
		Type      string      `json:"type"`
		Movie     *traktTitle `json:"movie"`
		Show      *traktTitle `json:"show"`
		Episode   *struct {
			Season int    `json:"season"`
			Number int    `json:"number"`
			Title  string `json:"title"`
		} `json:"episode"`
	}
	if _, err := t.get(t.userPath("/history?page=1&limit="+strconv.Itoa(limit)), &items); err != nil {
		return nil, err
	}
	plays := make([]TraktPlay, 0, len(items))
	for _, item := range items {
		switch {
		case item.Type == "movie" && item.Movie != nil:
			plays = append(plays, TraktPlay{
				Kind: "movie", Title: clip(item.Movie.Title, 120), Year: item.Movie.Year, Slug: item.Movie.IDs.Slug,
				id:        item.Movie.IDs.Trakt,
				WatchedAt: item.WatchedAt,
			})
		case item.Type == "episode" && item.Show != nil && item.Episode != nil:
			plays = append(plays, TraktPlay{
				Kind: "episode", Title: clip(item.Show.Title, 120), Year: item.Show.Year, Slug: item.Show.IDs.Slug,
				id:     item.Show.IDs.Trakt,
				Season: item.Episode.Season, Number: item.Episode.Number, Episode: clip(item.Episode.Title, 120),
				WatchedAt: item.WatchedAt,
			})
		}
	}
	if len(plays) > limit {
		plays = plays[:limit]
	}
	return plays, nil
}

// watchlist is the movies and shows the user wants to watch, the ones added
// last first, and how many there are in all. Movies and shows are two lists
// in Trakt; they are read apart and merged here.
func (t *traktReader) watchlist(limit int) ([]TraktListed, int, error) {
	type item struct {
		ListedAt string      `json:"listed_at"`
		Movie    *traktTitle `json:"movie"`
		Show     *traktTitle `json:"show"`
	}
	var (
		movies, shows         []item
		movieTotal, showTotal int
		moviesErr, showsErr   error
	)
	read := func(kind string, into *[]item) (int, error) {
		total, err := t.get(t.userPath("/watchlist/"+kind+"/added?sort_how=desc&page=1&limit="+strconv.Itoa(traktMaxListed)), into)
		if err != nil {
			return 0, err
		}
		// Without a total the rows that came are the least there are
		return max(total, len(*into)), nil
	}
	run := parallel{}
	run.do(func() { movieTotal, moviesErr = read("movies", &movies) })
	run.do(func() { showTotal, showsErr = read("shows", &shows) })
	if err := run.wait(); err != nil {
		return nil, 0, err
	}
	if moviesErr != nil {
		return nil, 0, moviesErr
	}
	if showsErr != nil {
		return nil, 0, showsErr
	}
	listed := make([]TraktListed, 0, len(movies)+len(shows))
	for _, entry := range movies {
		if entry.Movie != nil {
			listed = append(listed, TraktListed{Kind: "movie", Title: clip(entry.Movie.Title, 120), Year: entry.Movie.Year, Slug: entry.Movie.IDs.Slug, ListedAt: entry.ListedAt, id: entry.Movie.IDs.Trakt})
		}
	}
	for _, entry := range shows {
		if entry.Show != nil {
			listed = append(listed, TraktListed{Kind: "show", Title: clip(entry.Show.Title, 120), Year: entry.Show.Year, Slug: entry.Show.IDs.Slug, ListedAt: entry.ListedAt, id: entry.Show.IDs.Trakt})
		}
	}
	// Whatever order Trakt answered in, the newest come first
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].ListedAt > listed[j].ListedAt })
	if len(listed) > limit {
		listed = listed[:limit]
	}
	return listed, movieTotal + showTotal, nil
}

// trending is what the most people are watching right now
func (t *traktReader) trending(limit int) (*TraktTrending, error) {
	type item struct {
		Watchers int         `json:"watchers"`
		Movie    *traktTitle `json:"movie"`
		Show     *traktTitle `json:"show"`
	}
	var (
		movies, shows       []item
		moviesErr, showsErr error
	)
	run := parallel{}
	run.do(func() { _, moviesErr = t.get("/movies/trending?page=1&limit="+strconv.Itoa(limit), &movies) })
	run.do(func() { _, showsErr = t.get("/shows/trending?page=1&limit="+strconv.Itoa(limit), &shows) })
	if err := run.wait(); err != nil {
		return nil, err
	}
	if moviesErr != nil {
		return nil, moviesErr
	}
	if showsErr != nil {
		return nil, showsErr
	}
	trending := &TraktTrending{Shows: make([]TraktTrend, 0, len(shows)), Movies: make([]TraktTrend, 0, len(movies))}
	for _, entry := range shows {
		if entry.Show != nil && len(trending.Shows) < limit {
			trending.Shows = append(trending.Shows, TraktTrend{Title: clip(entry.Show.Title, 120), Year: entry.Show.Year, Slug: entry.Show.IDs.Slug, Watchers: entry.Watchers, id: entry.Show.IDs.Trakt})
		}
	}
	for _, entry := range movies {
		if entry.Movie != nil && len(trending.Movies) < limit {
			trending.Movies = append(trending.Movies, TraktTrend{Title: clip(entry.Movie.Title, 120), Year: entry.Movie.Year, Slug: entry.Movie.IDs.Slug, Watchers: entry.Watchers, id: entry.Movie.IDs.Trakt})
		}
	}
	return trending, nil
}

// Test checks the Client ID and the profile the way the widget reads them:
// a public profile whose history answers
func (trakt) Test(ctx context.Context, conn *Conn) error {
	user, err := traktUser(conn)
	if err != nil {
		return err
	}
	reader := &traktReader{ctx: ctx, conn: conn, user: user, slots: make(chan struct{}, traktParallel)}
	if _, err := reader.profile(); err != nil {
		return err
	}
	var page []json.RawMessage
	_, err = reader.get(reader.userPath("/history?page=1&limit=1"), &page)
	return err
}

// Fetch counts the watchlist and the plays, a request each
func (trakt) Fetch(ctx context.Context, conn *Conn) (*Payload, error) {
	user, err := traktUser(conn)
	if err != nil {
		return nil, err
	}
	reader := &traktReader{ctx: ctx, conn: conn, user: user, slots: make(chan struct{}, traktParallel)}
	count := func(path string) (int, error) {
		var page []json.RawMessage
		total, err := reader.get(reader.userPath(path), &page)
		if err != nil {
			return 0, err
		}
		// Without a total the rows that came are the least there are
		return max(total, len(page)), nil
	}
	plays, err := count("/history?page=1&limit=1")
	if err != nil {
		return nil, err
	}
	movies, err := count("/watchlist/movies/added?page=1&limit=1")
	if err != nil {
		return nil, err
	}
	shows, err := count("/watchlist/shows/added?page=1&limit=1")
	if err != nil {
		return nil, err
	}
	return &Payload{KPIs: map[string]any{
		"watchlist": movies + shows,
		"plays":     CompactCount(int64(plays)),
	}}, nil
}
