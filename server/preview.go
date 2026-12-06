package main

// Link previews (DESIGN.md 15, 15.3): a linked page's title, description
// and picture. Each member's own app reads them, never the server they're
// on: the desktop app in its main process (app/main/preview.js, the same
// rules), the browser client through its own local server (this file,
// served only with -browser-dir, on 127.0.0.1, for that PC's page).
// It never reads anything on the PC's own network (loopback, private and
// link-local addresses are refused at connect time, after DNS, so a name
// can't point it there), reads at most 512 KB of a page and 3 MB of a
// picture, and keeps what it found in memory for a few hours.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// Preview is what a link shows under its message.
type Preview struct {
	URL         string `json:"url"`
	Site        string `json:"site,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"` // a path on this server: /api/preview/img/{key}
	Color       string `json:"color,omitempty"` // the site's theme colour
}

type previewEntry struct {
	p    Preview
	err  bool
	at   time.Time
	wait chan struct{} // closed when the fetch is done
}

type previewImage struct {
	typ  string
	body []byte
	at   time.Time
}

type previews struct {
	mu     sync.Mutex
	pages  map[string]*previewEntry
	images map[string]*previewImage
	size   int
	slots  chan struct{} // fetches at once
	client *http.Client
}

const (
	previewTTL      = 6 * time.Hour
	previewMaxPage  = 512 << 10
	previewMaxImage = 3 << 20
	previewMaxTotal = 64 << 20 // pictures kept in memory
)

var errPreviewAddr = errors.New("not a public address")

// previewLocalOK lets the tests preview pages on this PC.
var previewLocalOK = false

// publicIP: an address on the internet, not this PC, the home network,
// a carrier's shared range or anything else that isn't the public internet.
func publicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 100 && v4[1]&0xc0 == 64 { // 100.64.0.0/10
			return false
		}
		if v4[0] == 0 || v4[0] >= 240 || (v4[0] == 192 && v4[1] == 0 && v4[2] == 0) || (v4[0] == 198 && v4[1]&0xfe == 18) {
			return false
		}
	}
	return true
}

func newPreviews() *previews {
	d := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil || (!publicIP(net.ParseIP(host)) && !previewLocalOK) {
				return errPreviewAddr
			}
			return nil
		},
	}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           d.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 6 * time.Second,
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
	}
	return &previews{
		pages:  map[string]*previewEntry{},
		images: map[string]*previewImage{},
		slots:  make(chan struct{}, 4),
		client: &http.Client{
			Transport: tr,
			Timeout:   10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 4 {
					return errors.New("too many redirects")
				}
				if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
					return errors.New("not a web link")
				}
				return nil
			},
		},
	}
}

func (pv *previews) get(ctx context.Context, raw string) (Preview, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(raw) > 2000 {
		return Preview{}, false
	}
	u.Fragment = ""
	key := u.String()
	pv.mu.Lock()
	e := pv.pages[key]
	if e != nil && time.Since(e.at) > previewTTL {
		delete(pv.pages, key)
		e = nil
	}
	if e == nil {
		if len(pv.pages) > 2000 {
			pv.prune()
		}
		e = &previewEntry{at: time.Now(), wait: make(chan struct{})}
		pv.pages[key] = e
		go pv.fetch(key, e)
	}
	pv.mu.Unlock()
	select {
	case <-e.wait:
	case <-ctx.Done():
		return Preview{}, false
	}
	return e.p, !e.err
}

// prune drops what's old (pv.mu held).
func (pv *previews) prune() {
	for k, e := range pv.pages {
		if time.Since(e.at) > previewTTL {
			delete(pv.pages, k)
		}
	}
	for k, im := range pv.images {
		if time.Since(im.at) > previewTTL {
			pv.size -= len(im.body)
			delete(pv.images, k)
		}
	}
}

func (pv *previews) fetch(key string, e *previewEntry) {
	defer close(e.wait)
	pv.slots <- struct{}{}
	defer func() { <-pv.slots }()
	p, err := pv.page(key)
	if err != nil {
		e.err = true
		return
	}
	e.p = p
}

func (pv *previews) request(raw, accept string) (*http.Response, error) {
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		return nil, err
	}
	// Some sites only give their preview tags to link-preview robots.
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ErisLinkPreview/1.0)")
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Language", "en")
	return pv.client.Do(req)
}

var (
	metaTag  = regexp.MustCompile(`(?is)<meta\s[^>]*>`)
	attrRe   = regexp.MustCompile(`(?is)([a-z:_-]+)\s*=\s*("([^"]*)"|'([^']*)'|([^\s>]+))`)
	titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// A video's title and channel come from YouTube's own oEmbed answer (Dev
// Notes #228). Videos whose uploader turned off embedding get no oEmbed
// answer (401), so for those the watch page itself is read: it's big (about
// 2 MB), and its title tags sit roughly halfway, so up to ytPage is read.
var (
	youtubeLink = regexp.MustCompile(`(?i)^https?://(?:www\.|m\.)?(?:youtube\.com/(?:watch|shorts/|live/|embed/)|youtu\.be/)`)
	ytOgTitle   = regexp.MustCompile(`(?i)<meta\s+property="og:title"\s+content="([^"]*)"`)
	ytChannel   = regexp.MustCompile(`(?i)<link\s+itemprop="name"\s+content="([^"]*)"`)
)

const ytPage = 1536 << 10

func ytResult(raw, title, channel string) (Preview, error) {
	if strings.TrimSpace(title) == "" {
		return Preview{}, errors.New("no preview")
	}
	return Preview{URL: raw, Site: "YouTube", Title: clip(strings.Join(strings.Fields(title), " "), 200), Description: clip(strings.Join(strings.Fields(channel), " "), 120)}, nil
}

func (pv *previews) youtube(raw string) (Preview, error) {
	resp, err := pv.request("https://www.youtube.com/oembed?format=json&url="+url.QueryEscape(raw), "application/json")
	if err != nil {
		return Preview{}, err
	}
	if resp.StatusCode == 200 {
		var j struct {
			Title  string `json:"title"`
			Author string `json:"author_name"`
		}
		err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&j)
		resp.Body.Close()
		if err != nil {
			return Preview{}, errors.New("no preview")
		}
		return ytResult(raw, j.Title, j.Author)
	}
	resp.Body.Close()
	if resp, err = pv.request(raw, "text/html"); err != nil {
		return Preview{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Preview{}, errors.New(resp.Status)
	}
	page, _ := io.ReadAll(io.LimitReader(resp.Body, ytPage))
	var title, channel string
	if m := ytOgTitle.FindSubmatch(page); m != nil {
		title = html.UnescapeString(string(m[1]))
	}
	if m := ytChannel.FindSubmatch(page); m != nil {
		channel = html.UnescapeString(string(m[1]))
	}
	return ytResult(raw, title, channel)
}

func (pv *previews) page(raw string) (Preview, error) {
	if youtubeLink.MatchString(raw) {
		return pv.youtube(raw)
	}
	resp, err := pv.request(raw, "text/html,application/xhtml+xml;q=0.9,image/*;q=0.8,*/*;q=0.5")
	if err != nil {
		return Preview{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Preview{}, errors.New(resp.Status)
	}
	final := resp.Request.URL
	p := Preview{URL: raw, Site: strings.TrimPrefix(final.Hostname(), "www.")}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "image/") {
		// A link straight to a picture: the picture.
		if key, ok := pv.keepImage(resp, ct); ok {
			p.Image = "/api/preview/img/" + key
			return p, nil
		}
		return Preview{}, errors.New("no preview")
	}
	if !strings.Contains(ct, "html") {
		return Preview{}, errors.New("not a page")
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, previewMaxPage))
	head := string(body)
	if i := strings.Index(strings.ToLower(head), "</head>"); i > 0 {
		head = head[:i]
	}
	meta := map[string]string{}
	for _, tag := range metaTag.FindAllString(head, -1) {
		a := map[string]string{}
		for _, m := range attrRe.FindAllStringSubmatch(tag, -1) {
			a[strings.ToLower(m[1])] = m[3] + m[4] + m[5]
		}
		k := strings.ToLower(a["property"] + a["name"])
		if k != "" && a["content"] != "" && meta[k] == "" {
			meta[k] = html.UnescapeString(a["content"])
		}
	}
	first := func(keys ...string) string {
		for _, k := range keys {
			if v := strings.TrimSpace(meta[k]); v != "" {
				return v
			}
		}
		return ""
	}
	p.Title = first("og:title", "twitter:title")
	if p.Title == "" {
		if m := titleTag.FindStringSubmatch(head); m != nil {
			p.Title = strings.TrimSpace(html.UnescapeString(m[1]))
		}
	}
	p.Description = first("og:description", "twitter:description", "description")
	if s := first("og:site_name"); s != "" {
		p.Site = s
	}
	if c := first("theme-color"); regexp.MustCompile(`^#[0-9a-fA-F]{3,8}$`).MatchString(c) {
		p.Color = c
	}
	p.Title = clip(strings.Join(strings.Fields(p.Title), " "), 200)
	p.Description = clip(strings.Join(strings.Fields(p.Description), " "), 350)
	p.Site = clip(p.Site, 80)
	if p.Title == "" && p.Description == "" {
		return Preview{}, errors.New("no preview")
	}
	if img := first("og:image:secure_url", "og:image", "og:image:url", "twitter:image", "twitter:image:src"); img != "" {
		if iu, err := final.Parse(img); err == nil && (iu.Scheme == "http" || iu.Scheme == "https") {
			if r, err := pv.request(iu.String(), "image/avif,image/webp,image/png,image/jpeg,image/gif;q=0.9"); err == nil {
				if key, ok := pv.keepImage(r, strings.ToLower(r.Header.Get("Content-Type"))); ok {
					p.Image = "/api/preview/img/" + key
				}
				r.Body.Close()
			}
		}
	}
	return p, nil
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
}

// keepImage keeps a picture (not SVG) in memory under a random key.
func (pv *previews) keepImage(resp *http.Response, ct string) (string, bool) {
	ct, _, _ = strings.Cut(ct, ";")
	switch ct {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif":
	default:
		return "", false
	}
	if resp.StatusCode != 200 || resp.ContentLength > previewMaxImage {
		return "", false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, previewMaxImage+1))
	if err != nil || len(body) > previewMaxImage || len(body) == 0 {
		return "", false
	}
	b := make([]byte, 16)
	rand.Read(b)
	key := hex.EncodeToString(b)
	pv.mu.Lock()
	defer pv.mu.Unlock()
	if pv.size+len(body) > previewMaxTotal {
		pv.prune()
		// Still too much: the oldest go.
		for pv.size+len(body) > previewMaxTotal && len(pv.images) > 0 {
			var oldK string
			var old time.Time
			for k, im := range pv.images {
				if oldK == "" || im.at.Before(old) {
					oldK, old = k, im.at
				}
			}
			pv.size -= len(pv.images[oldK].body)
			delete(pv.images, oldK)
		}
	}
	pv.images[key] = &previewImage{typ: ct, body: body, at: time.Now()}
	pv.size += len(body)
	return key, true
}

// previewRoutes: only for the browser client's own local server (main.go),
// which only its own page can use (browser.go checks the origin).
func previewRoutes(mux *http.ServeMux, pv *previews) {
	mux.HandleFunc("GET /api/preview", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		p, ok := pv.get(ctx, r.URL.Query().Get("u"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "no preview"})
			return
		}
		writeJSON(w, http.StatusOK, p)
	})
	// Pictures by their random key.
	mux.HandleFunc("GET /api/preview/img/{key}", func(w http.ResponseWriter, r *http.Request) {
		pv.mu.Lock()
		im := pv.images[r.PathValue("key")]
		pv.mu.Unlock()
		if im == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", im.typ)
		w.Header().Set("Cache-Control", "private, max-age=21600")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(im.body)
	})
}
