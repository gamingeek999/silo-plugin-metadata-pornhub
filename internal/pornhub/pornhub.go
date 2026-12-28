// Package pornhub reads Pornhub's public webmaster API.
package pornhub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/names"
	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/provider"
	"github.com/gamingeek999/silo-plugin-metadata-pornhub/internal/web"
)

const (
	Base      = "https://www.pornhub.com"
	userAgent = "silo-plugin-metadata/0.1"
	cacheTime = 30 * time.Minute // picture links stop working after some hours
	cacheSize = 1000
)

type Client struct {
	site  *web.Site
	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	videos []Video
	until  time.Time
}

func New(base string, gap time.Duration) *Client {
	s := web.New(base, gap)
	s.UserAgent = userAgent
	s.DefaultPause = 30 * time.Second
	return &Client{site: s, cache: map[string]cached{}}
}

type Video struct {
	ID         string `json:"video_id"`
	Title      string `json:"title"`
	Duration   string `json:"duration"`
	Published  string `json:"publish_date"`
	Thumb      string `json:"thumb"`
	Default    string `json:"default_thumb"`
	Categories []struct {
		Name string `json:"category"`
	} `json:"categories"`
	Pornstars []struct {
		Name string `json:"pornstar_name"`
	} `json:"pornstars"`
}

// The API reports a missing video or an empty search as an error.
const (
	codeNoVideos = "2001"
	codeNoVideo  = "2002"
)

func (c *Client) get(ctx context.Context, ref string) ([]Video, error) {
	c.mu.Lock()
	hit, ok := c.cache[ref]
	c.mu.Unlock()
	if ok && time.Now().Before(hit.until) {
		return hit.videos, nil
	}
	return c.ask(ctx, ref)
}

// ask fetches ref even when it is cached.
func (c *Client) ask(ctx context.Context, ref string) ([]Video, error) {
	var r struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
		Video   *Video          `json:"video"`
		Videos  []Video         `json:"videos"`
	}
	for try := 0; ; try++ {
		body, err := c.site.Do(ctx, http.MethodGet, ref, nil, nil)
		if err != nil {
			return nil, fmt.Errorf("pornhub: %w", err)
		}
		if err = json.Unmarshal([]byte(body), &r); err == nil {
			break
		}
		// Some answers are a page meant for a browser instead, and more of them
		// when asked too often.
		// It sticks to the connection.
		c.site.Reconnect()
		if try+1 == pageTries {
			c.site.Pause("")
			return nil, fmt.Errorf("pornhub sent something other than its API's JSON: %w", err)
		}
	}
	if code := strings.Trim(string(r.Code), `"`); code != "" && code != codeNoVideos && code != codeNoVideo {
		return nil, fmt.Errorf("pornhub error %s: %s", code, r.Message)
	}
	if r.Video != nil {
		r.Videos = []Video{*r.Video}
	}
	c.mu.Lock()
	if len(c.cache) >= cacheSize {
		clear(c.cache)
	}
	c.cache[ref] = cached{r.Videos, time.Now().Add(cacheTime)}
	c.mu.Unlock()
	return r.Videos, nil
}

var IDRE = regexp.MustCompile(`^(ph)?[0-9a-f]{13}$`)

// pageTries limits how often a request is made that gets a page for browsers.
const pageTries = 3

// pictureTries limits how often ByID asks for a picture Silo can load.
const pictureTries = 4

// loadable reports whether Silo can load the video's picture. The API names one
// of several picture hosts at random, and this one turns other sites away.
func (v *Video) loadable() bool {
	return !strings.Contains(v.Film().Poster, "://pix-cdn77.")
}

// ByID returns the video, or nil when it is gone.
func (c *Client) ByID(ctx context.Context, id string) (*Video, error) {
	if !IDRE.MatchString(id) {
		return nil, nil
	}
	ref := "/webmasters/video_by_id?thumbsize=large_hd&id=" + url.QueryEscape(id)
	v, err := c.get(ctx, ref)
	if err != nil || len(v) == 0 {
		return nil, err
	}
	for i := 1; i < pictureTries && !v[0].loadable(); i++ {
		again, err := c.ask(ctx, ref)
		if err != nil || len(again) == 0 {
			break // the rest of the answer is still good
		}
		v = again
	}
	return &v[0], nil
}

func (c *Client) Search(ctx context.Context, q string) ([]Video, error) {
	words := names.Words(q)
	if len(words) == 0 {
		return nil, nil
	}
	return c.get(ctx, "/webmasters/search?thumbsize=large_hd&search="+url.QueryEscape(strings.Join(words, " ")))
}

// queries are the searches to try. An uploader's name at the end does no harm:
// the search still puts the video first.
func queries(n names.Name) []string {
	if n.Full != "" {
		return []string{n.Title, n.Full}
	}
	return []string{n.Title}
}

// Find returns the video a file name stands for, or nil when unsure, and other
// search results.
func (c *Client) Find(ctx context.Context, n names.Name) (*Video, []Video, error) {
	var match *Video
	if IDRE.MatchString(n.ID) {
		v, err := c.ByID(ctx, n.ID)
		if err != nil {
			return nil, nil, err
		}
		match = v
	}
	var found []Video
	for _, q := range queries(n) {
		more, err := c.Search(ctx, q)
		if err != nil {
			return nil, nil, err
		}
		for i := range more {
			// The first is the most relevant; later ones are re-uploads.
			if match == nil && n.SameTitle(more[i].Title) {
				match = &more[i]
			}
		}
		if found == nil || match != nil {
			found = append(found, more...)
		}
		if match != nil {
			break
		}
	}
	others := 0
	for _, v := range found {
		if match == nil || v.ID != match.ID {
			others++
		}
	}
	if match != nil && others == 0 {
		// A long title finds only itself. Its first words find similar ones.
		w := names.Words(n.Title)
		more, err := c.Search(ctx, strings.Join(w[:min(3, len(w))], " "))
		if err != nil {
			return nil, nil, err
		}
		found = append(found, more...)
	}
	return match, found, nil
}

// notGenres are formats and labels in the category list.
var notGenres = map[string]bool{
	"hd-porn": true, "60fps": true, "60fps-1": true, "vertical-video": true, "verified-amateurs": true, "verified-models": true,
	"verified-couples": true, "exclusive": true, "popular-with-women": true, "closed-captions": true, "sfw": true, "described-video": true, "transgender": false,
}

func genre(slug string) string {
	w := strings.FieldsFunc(slug, func(r rune) bool { return r == '-' || r == ' ' })
	for i, s := range w {
		if len(s) <= 3 && (s == "pov" || s == "milf" || s == "bbw" || s == "joi") {
			w[i] = strings.ToUpper(s)
		} else if s != "" {
			w[i] = strings.ToUpper(s[:1]) + s[1:]
		}
	}
	return strings.Join(w, " ")
}

// minutes rounds "27:28" or "1:02:10" to minutes.
func minutes(d string) int {
	sec := 0
	for _, p := range strings.Split(d, ":") {
		n := 0
		fmt.Sscanf(p, "%d", &n)
		sec = sec*60 + n
	}
	if sec == 0 {
		return 0
	}
	return max(1, (sec+30)/60)
}

func (v *Video) Film() *provider.Film {
	f := &provider.Film{ID: v.ID, Title: strings.TrimSpace(v.Title), Runtime: minutes(v.Duration)}
	if t, err := time.Parse(time.DateTime, v.Published); err == nil {
		f.Date = t.Format(time.DateOnly)
	}
	for _, c := range v.Categories {
		if !notGenres[c.Name] {
			f.Genres = append(f.Genres, genre(c.Name))
		}
	}
	for _, p := range v.Pornstars {
		f.People = append(f.People, provider.Person{Name: p.Name, Kind: "Actor"})
	}
	f.Poster = v.Thumb
	if f.Poster == "" {
		f.Poster = v.Default
	}
	f.Backdrop = f.Poster
	return f
}

// AddPerformer credits name unless it is already there in some spelling.
func AddPerformer(f *provider.Film, name string) {
	if name == "" {
		return
	}
	for _, p := range f.People {
		if names.Squash(p.Name) == names.Squash(name) {
			return
		}
	}
	f.People = append(f.People, provider.Person{Name: name, Kind: "Actor"})
}

// "Title_Uploader_1080p", also with a tag or a copy's number after it.
var downloadRE = regexp.MustCompile(`^(.+)_([^_]+)_\d{3,4}p(?:_\d+)?(?:\s*\[[^\]]*\])?$`)

// FromPath takes a video file's name apart.
func FromPath(file string) names.Name {
	base := path.Base(file)
	base = strings.TrimSuffix(base, path.Ext(base))
	m := downloadRE.FindStringSubmatch(base)
	if m == nil {
		return names.Parse(strings.ReplaceAll(base, "_", " "))
	}
	title, uploader := strings.ReplaceAll(m[1], "_", " "), m[2]
	n := names.Parse(title)
	if n.ID != "" || names.Squash(n.Source) == names.Squash(uploader) {
		return n
	}
	return names.Name{Source: uploader, Title: title, PimpBunny: n.PimpBunny}
}
