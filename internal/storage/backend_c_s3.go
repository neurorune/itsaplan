package storage

import (
	"bytes"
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
	"strings"
	"time"
)

// s3Client is a minimal S3-compatible (AWS S3, RustFS, MinIO) object store client
// using path-style or virtual-hosted addressing and AWS Signature Version 4.
type s3Client struct {
	endpoint     *url.URL
	bucket       string
	region       string
	accessKey    string
	secretKey    string
	sessionToken string
	forcePath    bool
	http         *http.Client
}

type s3Object struct {
	*bytes.Reader
}

func (o *s3Object) Close() error { return nil }

func envFirst(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func newS3FromEnv() *s3Client {
	endpoint := strings.TrimRight(envFirst("S3_ENDPOINT", "RUSTFS_ENDPOINT", "RUSTFS_S3_ENDPOINT"), "/")
	bucket := envFirst("S3_BUCKET", "RUSTFS_BUCKET", "RUSTFS_S3_BUCKET")
	if endpoint == "" || bucket == "" {
		return nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil
	}
	region := envFirst("S3_REGION", "RUSTFS_REGION")
	if region == "" {
		region = "us-east-1"
	}
	forcePath := true
	if raw := envFirst("S3_FORCE_PATH_STYLE", "RUSTFS_FORCE_PATH_STYLE"); raw != "" {
		forcePath = raw == "1" || strings.EqualFold(raw, "true") || strings.EqualFold(raw, "yes")
	}
	return &s3Client{
		endpoint:     u,
		bucket:       bucket,
		region:       region,
		accessKey:    envFirst("S3_ACCESS_KEY_ID", "RUSTFS_ACCESS_KEY_ID", "RUSTFS_ACCESS_KEY"),
		secretKey:    envFirst("S3_SECRET_ACCESS_KEY", "RUSTFS_SECRET_ACCESS_KEY", "RUSTFS_SECRET_KEY"),
		sessionToken: envFirst("S3_SESSION_TOKEN"),
		forcePath:    forcePath,
		http: &http.Client{Timeout: 60 * time.Second, Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          10,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		}},
	}
}

func cAWSEscapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = cAWSEscape(part)
	}
	return strings.Join(parts, "/")
}

func cAWSEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func cHMACSHA256(key []byte, data string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(data))
	return m.Sum(nil)
}

func cSHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (c *s3Client) objectURL(key string) *url.URL {
	u := *c.endpoint
	basePath := strings.TrimRight(u.Path, "/")
	if c.forcePath {
		u.Path = basePath + "/" + c.bucket + "/" + strings.TrimLeft(key, "/")
	} else {
		u.Host = c.bucket + "." + u.Host
		u.Path = basePath + "/" + strings.TrimLeft(key, "/")
	}
	u.RawPath = ""
	return &u
}

// request signs and executes an S3 request for key.
func (c *s3Client) request(method, key string, body []byte, contentType string) (*http.Response, error) {
	u := c.objectURL(key)
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	day := now.Format("20060102")
	payloadHash := cSHA256Hex(body)

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, u.String(), reader)
	if err != nil {
		return nil, err
	}
	req.Host = u.Host
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if c.sessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", c.sessionToken)
	}

	// Canonical request.
	headers := map[string]string{
		"host":                 u.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if contentType != "" {
		headers["content-type"] = contentType
	}
	if c.sessionToken != "" {
		headers["x-amz-security-token"] = c.sessionToken
	}
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(strings.TrimSpace(headers[name]))
		canonicalHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(names, ";")
	canonicalURI := cAWSEscapePath(u.Path)
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		canonicalQuery(u.Query()),
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := day + "/" + c.region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		cSHA256Hex([]byte(canonicalRequest)),
	}, "\n")

	kDate := cHMACSHA256([]byte("AWS4"+c.secretKey), day)
	kRegion := cHMACSHA256(kDate, c.region)
	kService := cHMACSHA256(kRegion, "s3")
	kSigning := cHMACSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(cHMACSHA256(kSigning, stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		c.accessKey, scope, signedHeaders, signature))

	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		res.Body.Close()
		return nil, fmt.Errorf("object storage %s failed: %d %s", method, res.StatusCode, strings.TrimSpace(string(msg)))
	}
	return res, nil
}

func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	names := make([]string, 0, len(q))
	for name := range q {
		names = append(names, name)
	}
	sort.Strings(names)
	var parts []string
	for _, name := range names {
		vals := append([]string(nil), q[name]...)
		sort.Strings(vals)
		for _, v := range vals {
			parts = append(parts, cAWSEscape(name)+"="+cAWSEscape(v))
		}
	}
	return strings.Join(parts, "&")
}

func (c *s3Client) put(key string, data []byte, contentType string) error {
	res, err := c.request(http.MethodPut, key, data, contentType)
	if err != nil {
		return err
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return nil
}

func (c *s3Client) get(key string) ([]byte, string, error) {
	res, err := c.request(http.MethodGet, key, nil, "")
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, "", err
	}
	return data, res.Header.Get("Content-Type"), nil
}

func (c *s3Client) delete(key string) error {
	res, err := c.request(http.MethodDelete, key, nil, "")
	if err != nil {
		return err
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return nil
}

func (c *s3Client) size(key string) (int64, error) {
	res, err := c.request(http.MethodHead, key, nil, "")
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.ContentLength < 0 {
		return 0, errors.New("object size unavailable")
	}
	return res.ContentLength, nil
}
