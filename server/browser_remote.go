package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	errRemotePin   = errors.New("The server certificate does not match the join link. Ask its owner for the current link.")
	errRemoteIP    = errors.New("Browser join links must point to a public internet address.")
	remoteHostname = regexp.MustCompile(`^[a-zA-Z0-9.-]+$`)
	remoteMedia    = regexp.MustCompile(`^/api/(icon|(?:files|avatar|emoji|banner|packpics)/[^/]+)$`)
	remoteRoom     = regexp.MustCompile(`^/api/rooms/[0-9]+/(messages|voice|pins|table/pack)$`)
	remotePack     = regexp.MustCompile(`^/api/packs/[^/]+$`)
	remoteOutside  = regexp.MustCompile(`^/api/files/[A-Za-z0-9_-]+/(done|link)$`)
)

type browserRemote struct {
	mu         sync.Mutex
	transports map[string]*http.Transport
}

func (g *browserRemote) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/remote/"), "/", 3)
	if len(parts) != 3 {
		http.NotFound(w, r)
		return
	}
	address, fingerprint, route := parts[0], parts[1], "/"+parts[2]
	host, port, addressErr := net.SplitHostPort(address)
	portNumber, portErr := strconv.Atoi(port)
	pin, pinErr := base64.RawURLEncoding.Strict().DecodeString(fingerprint)
	if addressErr != nil || portErr != nil || portNumber < 1 || portNumber > 65535 ||
		pinErr != nil || len(pin) != sha256.Size || len(host) > 253 || !validRemoteHost(host) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Paste a complete Eris join link with its certificate fingerprint."})
		return
	}
	kind := remoteRequestKind(r.Method, route)
	if kind == "" || path.Clean(route) != route || strings.Contains(route, "\\") {
		http.NotFound(w, r)
		return
	}

	var certHash [sha256.Size]byte
	copy(certHash[:], pin)
	target := url.URL{Scheme: "https", Host: net.JoinHostPort(host, strconv.Itoa(portNumber))}
	proxy := httputil.ReverseProxy{
		Transport: remoteRoundTripper{g.transport(target.Host, host, certHash)},
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = target.Scheme
			pr.Out.URL.Host = target.Host
			pr.Out.URL.Path, pr.Out.URL.RawPath = route, ""
			pr.Out.Host = target.Host
			// The relay forwards Eris protocol headers and WebSocket negotiation only.
			for name := range pr.Out.Header {
				switch name {
				case "Authorization", "Content-Type", "Range", "If-Range",
					"Connection", "Upgrade", "Sec-Websocket-Key", "Sec-Websocket-Version",
					"Sec-Websocket-Protocol", "Sec-Websocket-Extensions":
				default:
					pr.Out.Header.Del(name)
				}
			}
		},
		ModifyResponse: func(res *http.Response) error {
			return filterRemoteResponse(res, kind)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			message := "Could not reach the Eris server securely. Check that it is online and the join link is current."
			switch {
			case errors.Is(err, errRemotePin):
				message = errRemotePin.Error()
			case errors.Is(err, errRemoteIP):
				message = errRemoteIP.Error()
			}
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": message})
		},
	}
	proxy.ServeHTTP(w, r)
}

func validRemoteHost(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.Zone() == ""
	}
	return host != "" && remoteHostname.MatchString(host)
}

func remoteRequestKind(method, route string) string {
	switch method + " " + route {
	case "GET /api/ws", "GET /rtc", "GET /rtc/v1":
		return "signal"
	case "GET /api/info", "GET /api/tests", "POST /api/join", "POST /api/diag",
		"POST /api/files", "POST /api/files/new", "POST /api/avatar", "POST /api/emoji", "POST /api/banner",
		"GET /api/search", "GET /api/packs", "POST /api/packs",
		"GET /rtc/validate", "GET /rtc/v1/validate":
		return "api"
	}
	if (method == http.MethodGet || method == http.MethodHead) && remoteMedia.MatchString(route) {
		return "media"
	}
	if remoteRoom.MatchString(route) && (method == http.MethodGet && (strings.HasSuffix(route, "/messages") || strings.HasSuffix(route, "/pins")) ||
		method == http.MethodPost && (strings.HasSuffix(route, "/voice") || strings.HasSuffix(route, "/table/pack"))) {
		return "api"
	}
	if remotePack.MatchString(route) && (method == http.MethodGet || method == http.MethodDelete) {
		return "api"
	}
	// Files in outside storage: the upload's end and a member's link (chat.go).
	if remoteOutside.MatchString(route) && (method == http.MethodPost && strings.HasSuffix(route, "/done") || method == http.MethodGet && strings.HasSuffix(route, "/link")) {
		return "api"
	}
	return ""
}

func filterRemoteResponse(res *http.Response, kind string) error {
	if res.StatusCode == http.StatusSwitchingProtocols {
		if kind != "signal" || !strings.EqualFold(res.Header.Get("Upgrade"), "websocket") {
			return errors.New("unexpected remote protocol upgrade")
		}
		for name := range res.Header {
			switch name {
			case "Connection", "Upgrade", "Sec-Websocket-Accept", "Sec-Websocket-Protocol", "Sec-Websocket-Extensions":
			default:
				res.Header.Del(name)
			}
		}
		return nil
	}
	if res.StatusCode >= 300 && res.StatusCode < 400 {
		return errors.New("remote redirects are not supported")
	}

	typ, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	headers := make(http.Header)
	for _, name := range []string{"Content-Encoding", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if value := res.Header.Get(name); value != "" {
			headers.Set(name, value)
		}
	}
	if kind == "media" {
		if inlineFileType(typ) {
			headers.Set("Content-Type", typ)
		} else {
			headers.Set("Content-Type", "application/octet-stream")
			headers.Set("Content-Disposition", "attachment")
		}
		if disposition, params, err := mime.ParseMediaType(res.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
			if headers.Get("Content-Disposition") != "" || disposition != "inline" {
				disposition = "attachment"
			}
			headers.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": params["filename"]}))
		}
	} else if typ == "application/json" {
		headers.Set("Content-Type", typ)
	} else {
		headers.Set("Content-Type", "text/plain; charset=utf-8")
	}
	res.Header = headers
	res.Trailer = nil
	return nil
}

func (g *browserRemote) transport(address, host string, pin [sha256.Size]byte) *http.Transport {
	key := address + "#" + base64.RawURLEncoding.EncodeToString(pin[:])
	g.mu.Lock()
	defer g.mu.Unlock()
	if transport := g.transports[key]; transport != nil {
		return transport
	}
	if g.transports == nil {
		g.transports = make(map[string]*http.Transport)
	}
	if len(g.transports) >= 16 {
		for old, transport := range g.transports {
			transport.CloseIdleConnections()
			delete(g.transports, old)
			break
		}
	}
	transport := &http.Transport{
		DialContext: dialPublicRemote,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
			ServerName: host,
			// Eris uses self-signed certificates. This check runs before HTTP
			// sends any credentials, including on reconnect and WebSocket dials.
			InsecureSkipVerify: true,
			VerifyConnection: func(c tls.ConnectionState) error {
				if len(c.PeerCertificates) == 0 || sha256.Sum256(c.PeerCertificates[0].Raw) != pin {
					return errRemotePin
				}
				return nil
			},
		},
		TLSHandshakeTimeout:    8 * time.Second,
		ResponseHeaderTimeout:  15 * time.Second,
		MaxResponseHeaderBytes: 32 << 10,
		IdleConnTimeout:        time.Minute,
		MaxIdleConnsPerHost:    4,
	}
	g.transports[key] = transport
	return transport
}

// Drop tracing values so ReverseProxy cannot forward an upstream informational
// response (such as 103 Early Hints) before filterRemoteResponse checks it.
type remoteRoundTripper struct{ *http.Transport }
type remoteRequestContext struct{ context.Context }

func (remoteRequestContext) Value(any) any { return nil }

func (t remoteRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return t.Transport.RoundTrip(r.WithContext(remoteRequestContext{r.Context()}))
}

var nonPublicRemotePrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}
var publicIPv6 = netip.MustParsePrefix("2000::/3")

func publicRemoteIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !publicIPv6.Contains(ip) {
		return false
	}
	for _, prefix := range nonPublicRemotePrefixes {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func dialPublicRemote(ctx context.Context, network, address string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	var dialErr error = errRemoteIP
	for _, ip := range ips {
		if !publicRemoteIP(ip) {
			continue
		}
		// Dial this exact, checked destination so DNS cannot change it between
		// the check and the TCP connection.
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
		dialErr = err
	}
	return nil, dialErr
}
