package integrations

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Personal fork (docs/PERSONAL.md): the posters of the Trakt widget. Trakt
// asks every app to keep its own copy of an image and never load it from
// Trakt's servers in a page, so a poster is downloaded once, kept in the
// uploads volume and served from there. A title costs two requests the
// first time it shows up (where its poster is, and the poster) and none
// after that.

// TraktPosterDir is where the posters are kept. A var so tests can use a
// directory of their own.
var TraktPosterDir = "uploads/trakt-posters"

// TraktPosterName is the name of a poster file: the kind of title, its
// Trakt ID and the type of image
var TraktPosterName = regexp.MustCompile(`^(movie|show)-[0-9]{1,12}\.(webp|jpg|png)$`)

const (
	traktPosterMaxBytes = 2 << 20
	// A title without a poster, or whose poster could not be had, is not
	// asked about again for this long
	traktPosterMissKeep = 12 * time.Hour
	// Posters are an extra: they stop this long before the report is due,
	// so that it still arrives
	traktPosterReserve = 1500 * time.Millisecond
	// A poster no report has used for this long is deleted, once a day
	traktPosterKeep       = 45 * 24 * time.Hour
	traktPosterPruneEvery = 24 * time.Hour
	traktPosterPruneKey   = "trakt-posters-pruned"
)

var traktPosterTypes = []string{"webp", "jpg", "png"}

// traktPosterURL makes the address Trakt gives for an image (a host and a
// path, without the scheme) into one to download, and refuses anything that
// is not Trakt's over HTTPS. A var so tests can point it at their server.
var traktPosterURL = func(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "trakt.tv" && !strings.HasSuffix(host, ".trakt.tv") {
		return "", false
	}
	return parsed.String(), true
}

type traktPosterKey struct {
	kind string // movie or show
	id   int
}

func (k traktPosterKey) String() string { return k.kind + "-" + strconv.Itoa(k.id) }

// posters gives every title of the report its poster. Nothing here fails
// the report: a title without a poster is shown without one.
func (t *traktReader) posters(report *TraktReport, now time.Time) {
	wanted := map[traktPosterKey][]*string{}
	want := func(kind string, id int, into *string) {
		if id > 0 {
			key := traktPosterKey{kind, id}
			wanted[key] = append(wanted[key], into)
		}
	}
	for i := range report.Upcoming {
		want("show", report.Upcoming[i].id, &report.Upcoming[i].Poster)
	}
	for i := range report.History {
		kind := "show"
		if report.History[i].Kind == "movie" {
			kind = "movie"
		}
		want(kind, report.History[i].id, &report.History[i].Poster)
	}
	for i := range report.Watchlist {
		want(report.Watchlist[i].Kind, report.Watchlist[i].id, &report.Watchlist[i].Poster)
	}
	if report.Trending != nil {
		for i := range report.Trending.Shows {
			want("show", report.Trending.Shows[i].id, &report.Trending.Shows[i].Poster)
		}
		for i := range report.Trending.Movies {
			want("movie", report.Trending.Movies[i].id, &report.Trending.Movies[i].Poster)
		}
	}
	if len(wanted) == 0 {
		return
	}

	reader := *t
	if deadline, ok := t.ctx.Deadline(); ok {
		ctx, cancel := context.WithDeadline(t.ctx, deadline.Add(-traktPosterReserve))
		defer cancel()
		reader.ctx = ctx
	}
	run := parallel{}
	for key, targets := range wanted {
		run.do(func() {
			name := reader.poster(key, now)
			for _, target := range targets {
				*target = name
			}
		})
	}
	// A panic in one poster is not worth the report either
	_ = run.wait()
	t.prunePosters(now)
}

// poster is the file name of the poster of a title, "" without one. A kept
// poster is marked as used; a new one is found and downloaded.
func (t *traktReader) poster(key traktPosterKey, now time.Time) string {
	for _, ext := range traktPosterTypes {
		name := key.String() + "." + ext
		path := filepath.Join(TraktPosterDir, name)
		if _, err := os.Stat(path); err == nil {
			_ = os.Chtimes(path, now, now)
			return name
		}
	}
	missKey := "trakt-poster-miss:" + key.String()
	if t.conn.State != nil {
		if stored, ok := t.conn.State.Get(missKey); ok {
			if until, err := time.Parse(time.RFC3339, stored); err == nil && now.Before(until) {
				return ""
			}
		}
	}
	name, err := t.fetchPoster(key)
	if err == nil {
		return name
	}
	// Running out of time says nothing about the poster: the next report
	// tries again
	if t.ctx.Err() == nil && t.conn.State != nil {
		t.conn.State.Set(missKey, now.Add(traktPosterMissKeep).Format(time.RFC3339))
	}
	return ""
}

// fetchPoster asks Trakt where the poster of a title is, downloads it and
// keeps it
func (t *traktReader) fetchPoster(key traktPosterKey) (string, error) {
	var title struct {
		Images struct {
			Poster []string `json:"poster"`
		} `json:"images"`
	}
	path := fmt.Sprintf("/%ss/%d?extended=images", key.kind, key.id)
	if _, err := t.get(path, &title); err != nil {
		return "", err
	}
	if len(title.Images.Poster) == 0 {
		return "", errors.New("the title has no poster")
	}
	address, ok := traktPosterURL(title.Images.Poster[0])
	if !ok {
		return "", errors.New("the poster is not on Trakt's servers")
	}

	select {
	case t.slots <- struct{}{}:
		defer func() { <-t.slots }()
	case <-t.ctx.Done():
		return "", t.ctx.Err()
	}
	req, err := http.NewRequestWithContext(t.ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	// The Client ID is for the API; the image server gets none of it
	req.Header.Set("User-Agent", traktUserAgent)
	req.Header.Set("Accept", "image/webp,image/*")
	resp, err := t.conn.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the poster returned status %d", resp.StatusCode)
	}
	image, err := io.ReadAll(io.LimitReader(resp.Body, traktPosterMaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(image) > traktPosterMaxBytes {
		return "", errors.New("the poster is too large")
	}
	ext := traktImageType(image)
	if ext == "" {
		return "", errors.New("the poster is not an image")
	}
	name := key.String() + "." + ext
	if err := writePoster(name, image); err != nil {
		return "", err
	}
	return name, nil
}

// traktImageType tells a WebP, a JPEG or a PNG by its first bytes, whatever
// the server called it: the file is served by its extension
func traktImageType(image []byte) string {
	switch {
	case len(image) >= 12 && bytes.Equal(image[:4], []byte("RIFF")) && bytes.Equal(image[8:12], []byte("WEBP")):
		return "webp"
	case len(image) >= 3 && bytes.Equal(image[:3], []byte{0xFF, 0xD8, 0xFF}):
		return "jpg"
	case len(image) >= 8 && bytes.Equal(image[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return "png"
	}
	return ""
}

// writePoster keeps a poster. It is written aside and renamed, so a reader
// never finds half a file.
func writePoster(name string, image []byte) error {
	if err := os.MkdirAll(TraktPosterDir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(TraktPosterDir, ".poster-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	_, err = file.Write(image)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(temp, 0o644)
	}
	if err == nil {
		err = os.Rename(temp, filepath.Join(TraktPosterDir, name))
	}
	if err != nil {
		_ = os.Remove(temp)
	}
	return err
}

// prunePosters deletes, once a day, the posters no report has used in a
// while: what is trending changes every day and would pile up
func (t *traktReader) prunePosters(now time.Time) {
	if t.conn.State == nil {
		return
	}
	if stored, ok := t.conn.State.Get(traktPosterPruneKey); ok {
		if last, err := time.Parse(time.RFC3339, stored); err == nil && now.Sub(last) < traktPosterPruneEvery {
			return
		}
	}
	t.conn.State.Set(traktPosterPruneKey, now.Format(time.RFC3339))
	entries, err := os.ReadDir(TraktPosterDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || !TraktPosterName.MatchString(entry.Name()) {
			continue
		}
		if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > traktPosterKeep {
			_ = os.Remove(filepath.Join(TraktPosterDir, entry.Name()))
		}
	}
}
