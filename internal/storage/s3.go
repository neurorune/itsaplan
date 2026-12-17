package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

// S3 is a minimal S3-compatible blob store using AWS Signature Version 4. It
// supports RustFS, MinIO and AWS S3 with path-style or virtual-hosted requests
// and has no external SDK dependency.
type S3 struct {
	Endpoint        string // e.g. http://rustfs:9000
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	SessionToken    string
	ForcePathStyle  bool
	HTTP            *http.Client
	now             func() time.Time
}

// NewS3 builds an S3 client. Endpoint and bucket are required; credentials may
// be empty only when the environment supplies AWS_ACCESS_KEY_ID/AWS_SECRET_ACCESS_KEY.
func NewS3(endpoint, bucket, region, accessKey, secretKey, sessionToken string, forcePathStyle bool) (*S3, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	bucket = strings.TrimSpace(bucket)
	if endpoint == "" || bucket == "" {
		return nil, fmt.Errorf("S3 storage is not configured: set S3_ENDPOINT and S3_BUCKET")
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("S3_ENDPOINT must be a valid http(s) URL")
	}
	if accessKey == "" {
		accessKey = os.Getenv("AWS_ACCESS_KEY_ID")
	}
	if secretKey == "" {
		secretKey = os.Getenv("AWS_SECRET_ACCESS_KEY")
	}
	if sessionToken == "" {
		sessionToken = os.Getenv("AWS_SESSION_TOKEN")
	}
	if (accessKey == "") != (secretKey == "") {
		return nil, fmt.Errorf("S3 storage is misconfigured: set both S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY, or neither")
	}
	if accessKey == "" {
		return nil, fmt.Errorf("S3 credentials are required: set S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY")
	}
	if region == "" {
		region = "us-east-1"
	}
	return &S3{
		Endpoint:        endpoint,
		Bucket:          bucket,
		Region:          region,
		AccessKeyID:     accessKey,
		SecretAccessKey: secretKey,
		SessionToken:    sessionToken,
		ForcePathStyle:  forcePathStyle,
		HTTP:            &http.Client{Timeout: 120 * time.Second},
		now:             time.Now,
	}, nil
}

// NewS3FromEnv reads the upstream-compatible S3_* environment variables.
func NewS3FromEnv() (*S3, error) {
	forcePath := !strings.EqualFold(strings.TrimSpace(os.Getenv("S3_FORCE_PATH_STYLE")), "false")
	return NewS3(
		os.Getenv("S3_ENDPOINT"),
		os.Getenv("S3_BUCKET"),
		os.Getenv("S3_REGION"),
		os.Getenv("S3_ACCESS_KEY_ID"),
		os.Getenv("S3_SECRET_ACCESS_KEY"),
		os.Getenv("S3_SESSION_TOKEN"),
		forcePath,
	)
}

func (s *S3) timestamp() time.Time {
	if s.now != nil {
		return s.now().UTC()
	}
	return time.Now().UTC()
}

// objectURL returns the request URL and the host used for signing.
func (s *S3) objectURL(key string) (string, string, error) {
	base, err := url.Parse(s.Endpoint)
	if err != nil {
		return "", "", err
	}
	host := base.Host
	basePath := strings.TrimRight(base.Path, "/")
	var objectPath string
	if s.ForcePathStyle {
		objectPath = basePath + "/" + awsEscape(s.Bucket) + "/" + awsEscapePath(key)
	} else {
		host = s.Bucket + "." + base.Hostname()
		if base.Port() != "" {
			host += ":" + base.Port()
		}
		objectPath = basePath + "/" + awsEscapePath(key)
	}
	u := base.Scheme + "://" + host + objectPath
	return u, host, nil
}

func awsEscapePath(p string) string {
	parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, part := range parts {
		parts[i] = awsEscape(part)
	}
	return strings.Join(parts, "/")
}

func awsEscape(v string) string {
	const hexDigits = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(hexDigits[c>>4])
			b.WriteByte(hexDigits[c&15])
		}
	}
	return b.String()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func (s *S3) sign(req *http.Request, method, canonicalURI, host string, payloadHash string) {
	now := s.timestamp()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	req.Header.Set("Host", host)
	if s.SessionToken != "" {
		req.Header.Set("x-amz-security-token", s.SessionToken)
	}
	headers := map[string]string{
		"host":                 host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if s.SessionToken != "" {
		headers["x-amz-security-token"] = s.SessionToken
	}
	var names []string
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	var canonicalHeaders strings.Builder
	for _, name := range names {
		canonicalHeaders.WriteString(name + ":" + strings.TrimSpace(headers[name]) + "\n")
	}
	signedHeaders := strings.Join(names, ";")
	canonicalRequest := method + "\n" + canonicalURI + "\n\n" + canonicalHeaders.String() + "\n" + signedHeaders + "\n" + payloadHash
	scope := dateStamp + "/" + s.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonicalRequest))
	kDate := hmacSHA256([]byte("AWS4"+s.SecretAccessKey), dateStamp)
	kRegion := hmacSHA256(kDate, s.Region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.AccessKeyID+"/"+scope+
		", SignedHeaders="+signedHeaders+", Signature="+signature)
}

func (s *S3) request(ctx context.Context, method, key string, body []byte, contentType string) (*http.Response, error) {
	if !validKey(key) {
		return nil, fmt.Errorf("invalid storage key")
	}
	base, err := url.Parse(s.Endpoint)
	if err != nil {
		return nil, err
	}
	objectURL, host, err := s.objectURL(key)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, objectURL, reader)
	if err != nil {
		return nil, err
	}
	payloadHash := sha256Hex(nil)
	if body != nil {
		payloadHash = sha256Hex(body)
	}
	// The canonical URI is the escaped path exactly as encoded on the wire.
	u, _ := url.Parse(objectURL)
	canonicalURI := u.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	s.sign(req, method, canonicalURI, host, payloadHash)
	client := s.HTTP
	if client == nil {
		client = &http.Client{Timeout: 120 * time.Second}
	}
	_ = base
	return client.Do(req)
}

func (s *S3) failure(res *http.Response) error {
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	return fmt.Errorf("s3 %s: HTTP %d: %s", res.Request.Method, res.StatusCode, strings.TrimSpace(string(data)))
}

// Save uploads src under a random key and returns that key and the byte count.
func (s *S3) Save(src io.Reader, filename string) (string, int64, error) {
	return s.SaveLimited(src, filename, 0)
}

// SaveLimited uploads src up to maxBytes (0 means unlimited). It enforces the
// limit before opening a request so an oversized upload never reaches the store.
func (s *S3) SaveLimited(src io.Reader, filename string, maxBytes int64) (string, int64, error) {
	reader := src
	if maxBytes > 0 {
		reader = io.LimitReader(src, maxBytes+1)
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", 0, err
	}
	if maxBytes > 0 && int64(len(data)) > maxBytes {
		return "", 0, ErrTooLarge
	}
	ext := safeExtension(filename)
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", 0, err
	}
	key := hex.EncodeToString(buf) + ext
	if !validKey(key) {
		return "", 0, fmt.Errorf("could not generate a valid storage key")
	}
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = "application/octet-stream"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := s.request(ctx, http.MethodPut, key, data, ct)
	if err != nil {
		return "", 0, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", 0, s.failure(res)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return key, int64(len(data)), nil
}

// Open downloads and returns a seekable reader for key.
func (s *S3) Open(key string) (io.ReadSeekCloser, string, error) {
	if !validKey(key) {
		return nil, "", fmt.Errorf("invalid storage key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	res, err := s.request(ctx, http.MethodGet, key, nil, "")
	if err != nil {
		return nil, "", err
	}
	if res.StatusCode == http.StatusNotFound {
		res.Body.Close()
		return nil, "", os.ErrNotExist
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, "", s.failure(res)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, "", err
	}
	ct := res.Header.Get("Content-Type")
	if ct == "" {
		ct = mime.TypeByExtension(path.Ext(key))
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	return &memReadSeekCloser{Reader: bytes.NewReader(data)}, ct, nil
}

// Delete removes key. A missing object is treated as success.
func (s *S3) Delete(key string) error {
	if !validKey(key) {
		return fmt.Errorf("invalid storage key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := s.request(ctx, http.MethodDelete, key, nil, "")
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotFound {
		res.Body.Close()
		return nil
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return s.failure(res)
	}
	_, _ = io.Copy(io.Discard, res.Body)
	res.Body.Close()
	return nil
}

// Size returns the object size via HEAD.
func (s *S3) Size(key string) (int64, error) {
	if !validKey(key) {
		return 0, fmt.Errorf("invalid storage key")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := s.request(ctx, http.MethodHead, key, nil, "")
	if err != nil {
		return 0, err
	}
	if res.StatusCode == http.StatusNotFound {
		res.Body.Close()
		return 0, os.ErrNotExist
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return 0, s.failure(res)
	}
	length := res.ContentLength
	res.Body.Close()
	return length, nil
}

type memReadSeekCloser struct{ *bytes.Reader }

func (m *memReadSeekCloser) Close() error { return nil }
