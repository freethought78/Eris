package main

// Outside storage for files (DESIGN.md 16.28): Cloudflare R2, or any storage
// that speaks S3. A server given its details (-files-r2 FILE) hands the apps
// short-lived signed links: the apps send files there and fetch them from
// there, encrypted (efile.go), so the bytes never pass through the server.
// The signing is AWS's Signature Version 4 in its link form; no SDK.
//
// The details file, key = value per line (# for notes):
//
//	endpoint = https://ACCOUNT.r2.cloudflarestorage.com
//	files_bucket = eris-files
//	backups_bucket = eris-backups
//	access_key_id = ...
//	secret_access_key = ...

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type r2Store struct {
	endpoint *url.URL
	bucket   string // the files
	backups  string // the nightly backups ("" for none)
	keyID    string
	secret   string
	region   string // "auto" for R2
	prefix   string // this server's place in the buckets: its fingerprint
	client   *http.Client
}

func loadR2(path, prefix string) (*r2Store, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	v := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, val, ok := strings.Cut(line, "=")
		if ok {
			v[strings.TrimSpace(k)] = strings.TrimSpace(val)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	for _, k := range []string{"endpoint", "files_bucket", "access_key_id", "secret_access_key"} {
		if v[k] == "" {
			return nil, fmt.Errorf("%s: no %s", path, k)
		}
	}
	ep, err := url.Parse(v["endpoint"])
	if err != nil || ep.Scheme != "https" || ep.Host == "" {
		return nil, fmt.Errorf("%s: the endpoint must be an https:// address", path)
	}
	return &r2Store{
		endpoint: ep, bucket: v["files_bucket"], backups: v["backups_bucket"],
		keyID: v["access_key_id"], secret: v["secret_access_key"], region: "auto",
		prefix: prefix, client: &http.Client{Timeout: 2 * time.Minute},
	}, nil
}

// object: a file's name in the bucket.
func (r *r2Store) object(id string) string { return r.prefix + "/" + id }

// s3Escape: S3's URI encoding (RFC 3986 unreserved characters kept; "/"
// kept too when it's a path).
func s3Escape(s string, path bool) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '~' || path && c == '/' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func hmacSHA(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

// presign: a link that allows one kind of request (method) on one object for
// a while. With length >= 0, a PUT must send exactly that many bytes.
func (r *r2Store) presign(method, bucket, object string, expires time.Duration, length int64, now time.Time) string {
	now = now.UTC()
	date, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	scope := date + "/" + r.region + "/s3/aws4_request"
	path := "/" + s3Escape(bucket, false) + "/" + s3Escape(object, true)
	if bucket == "" { // the bucket in the host name (AWS's own examples)
		path = "/" + s3Escape(object, true)
	}
	headers, signed := "host:"+r.endpoint.Host+"\n", "host"
	if length >= 0 {
		headers, signed = "content-length:"+strconv.FormatInt(length, 10)+"\n"+headers, "content-length;host"
	}
	q := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    r.keyID + "/" + scope,
		"X-Amz-Date":          stamp,
		"X-Amz-Expires":       strconv.Itoa(int(expires / time.Second)),
		"X-Amz-SignedHeaders": signed,
	}
	names := make([]string, 0, len(q))
	for k := range q {
		names = append(names, k)
	}
	sort.Strings(names)
	var query strings.Builder
	for i, k := range names {
		if i > 0 {
			query.WriteByte('&')
		}
		query.WriteString(s3Escape(k, false) + "=" + s3Escape(q[k], false))
	}
	canonical := strings.Join([]string{method, path, query.String(), headers, signed, "UNSIGNED-PAYLOAD"}, "\n")
	sum := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	k := hmacSHA([]byte("AWS4"+r.secret), date)
	k = hmacSHA(k, r.region)
	k = hmacSHA(k, "s3")
	k = hmacSHA(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA(k, toSign))
	return r.endpoint.Scheme + "://" + r.endpoint.Host + path + "?" + query.String() + "&X-Amz-Signature=" + sig
}

// do makes one request through a signed link (the server's own uses).
func (r *r2Store) do(ctx context.Context, method, bucket, object string, body []byte) (*http.Response, error) {
	length := int64(-1)
	var rd io.Reader
	if body != nil {
		length = int64(len(body))
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, r.presign(method, bucket, object, 5*time.Minute, length, time.Now()), rd)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = length
	}
	return r.client.Do(req)
}

func (r *r2Store) check(res *http.Response, err error, ok ...int) error {
	if err != nil {
		return err
	}
	defer res.Body.Close()
	for _, c := range ok {
		if res.StatusCode == c {
			return nil
		}
	}
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	return fmt.Errorf("storage answered %d %s", res.StatusCode, strings.TrimSpace(string(msg)))
}

// size: how many bytes an object holds (-1, nil: there's none).
func (r *r2Store) size(ctx context.Context, object string) (int64, error) {
	res, err := r.do(ctx, http.MethodHead, r.bucket, object, nil)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return res.ContentLength, nil
	case http.StatusNotFound:
		return -1, nil
	}
	return 0, fmt.Errorf("storage answered %d", res.StatusCode)
}

// remove deletes an object (one that's already gone is fine).
func (r *r2Store) remove(ctx context.Context, bucket, object string) error {
	res, err := r.do(ctx, http.MethodDelete, bucket, object, nil)
	return r.check(res, err, http.StatusNoContent, http.StatusOK, http.StatusNotFound)
}

// put stores an object the server made itself (a backup).
func (r *r2Store) put(ctx context.Context, bucket, object string, body []byte) error {
	if bucket == "" {
		return errors.New("no bucket for it")
	}
	res, err := r.do(ctx, http.MethodPut, bucket, object, body)
	return r.check(res, err, http.StatusOK)
}
