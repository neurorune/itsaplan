package worker

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	pushRecordSize        = 4096
	pushMaxPlaintextBytes = 3993
	vapidTokenLifetime    = 12 * time.Hour
)

func b64urlDecode(v string) ([]byte, error) {
	v = strings.TrimSpace(v)
	if b, err := base64.RawURLEncoding.DecodeString(v); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(v); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(v); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(v)
}

func b64urlEncode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func hkdfSHA256(salt, ikm, info []byte, length int) ([]byte, error) {
	if length <= 0 || length > 255*32 {
		return nil, errors.New("invalid hkdf length")
	}
	if len(salt) == 0 {
		salt = make([]byte, sha256.Size)
	}
	extract := hmac.New(sha256.New, salt)
	extract.Write(ikm)
	prk := extract.Sum(nil)
	out := make([]byte, 0, length)
	var prev []byte
	for counter := byte(1); len(out) < length; counter++ {
		mac := hmac.New(sha256.New, prk)
		mac.Write(prev)
		mac.Write(info)
		mac.Write([]byte{counter})
		prev = mac.Sum(nil)
		out = append(out, prev...)
	}
	return out[:length], nil
}

// encryptPushPayload implements RFC 8291 aes128gcm encryption for one browser
// subscription (p256dh + auth, both base64url).
func encryptPushPayload(plaintext []byte, p256dh, auth string) ([]byte, error) {
	if len(plaintext) > pushMaxPlaintextBytes {
		return nil, fmt.Errorf("push payload is over %d bytes", pushMaxPlaintextBytes)
	}
	uaBytes, err := b64urlDecode(p256dh)
	if err != nil {
		return nil, errors.New("invalid p256dh key")
	}
	if len(uaBytes) == 64 {
		uaBytes = append([]byte{0x04}, uaBytes...)
	}
	uaPublic, err := ecdh.P256().NewPublicKey(uaBytes)
	if err != nil {
		return nil, errors.New("invalid p256dh key")
	}
	authSecret, err := b64urlDecode(auth)
	if err != nil || len(authSecret) == 0 {
		return nil, errors.New("invalid auth secret")
	}
	curve := ecdh.P256()
	sender, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	ecdhSecret, err := sender.ECDH(uaPublic)
	if err != nil {
		return nil, err
	}
	asPublic := sender.PublicKey().Bytes()
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaBytes)+len(asPublic))
	keyInfo = append(keyInfo, []byte("WebPush: info\x00")...)
	keyInfo = append(keyInfo, uaBytes...)
	keyInfo = append(keyInfo, asPublic...)
	ikm, err := hkdfSHA256(authSecret, ecdhSecret, keyInfo, 32)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	cek, err := hkdfSHA256(salt, ikm, []byte("Content-Encoding: aes128gcm\x00"), 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdfSHA256(salt, ikm, []byte("Content-Encoding: nonce\x00"), 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	record := make([]byte, 0, len(plaintext)+1)
	record = append(record, plaintext...)
	record = append(record, 0x02) // last-record marker
	ciphertext := gcm.Seal(nil, nonce, record, nil)
	header := make([]byte, 21+len(asPublic))
	copy(header[0:16], salt)
	binary.BigEndian.PutUint32(header[16:20], pushRecordSize)
	header[20] = byte(len(asPublic))
	copy(header[21:], asPublic)
	out := make([]byte, 0, len(header)+len(ciphertext))
	out = append(out, header...)
	out = append(out, ciphertext...)
	return out, nil
}

// vapidAuthorization builds the RFC 8292 Authorization header for a push
// endpoint using the configured VAPID public/private keys.
func vapidAuthorization(endpoint, publicKey, privateKey, subject string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errors.New("invalid push endpoint")
	}
	pubBytes, err := b64urlDecode(publicKey)
	if err != nil {
		return "", errors.New("invalid VAPID public key")
	}
	if len(pubBytes) == 64 {
		pubBytes = append([]byte{0x04}, pubBytes...)
	}
	if len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return "", errors.New("invalid VAPID public key")
	}
	curve := elliptic.P256()
	x := new(big.Int).SetBytes(pubBytes[1:33])
	y := new(big.Int).SetBytes(pubBytes[33:65])
	if !curve.IsOnCurve(x, y) {
		return "", errors.New("invalid VAPID public key point")
	}
	privBytes, err := b64urlDecode(privateKey)
	if err != nil || len(privBytes) == 0 {
		return "", errors.New("invalid VAPID private key")
	}
	d := new(big.Int).SetBytes(privBytes)
	if d.Sign() <= 0 || d.Cmp(curve.Params().N) >= 0 {
		return "", errors.New("invalid VAPID private key")
	}
	priv := &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: curve, X: x, Y: y},
		D:         d,
	}
	if subject == "" {
		subject = "mailto:admin@localhost"
	}
	if !strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://") {
		subject = "mailto:" + subject
	}
	header, _ := json.Marshal(map[string]any{"typ": "JWT", "alg": "ES256"})
	claims, _ := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": time.Now().Add(vapidTokenLifetime).Unix(),
		"sub": subject,
	})
	unsigned := b64urlEncode(header) + "." + b64urlEncode(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return "", err
	}
	size := (curve.Params().BitSize + 7) / 8
	sig := make([]byte, 2*size)
	r.FillBytes(sig[:size])
	s.FillBytes(sig[size:])
	token := unsigned + "." + b64urlEncode(sig)
	return "vapid t=" + token + ", k=" + b64urlEncode(pubBytes), nil
}

// sendPush encrypts and posts one notification to a browser push endpoint.
// It returns (delivered, retryable, error). A 404/410 removes the dead
// subscription; a missing VAPID configuration is a permanent failure rather
// than a fake success.
func (w *Worker) sendPush(ctx context.Context, recipient string, rawPayload []byte) (bool, bool, string) {
	subID, err := strconv.Atoi(strings.TrimSpace(recipient))
	if err != nil || subID <= 0 {
		return false, false, "invalid push subscription id"
	}
	sub, err := w.st.PushSubscriptionByID(ctx, subID)
	if err != nil {
		return false, false, "push subscription not found"
	}
	if !w.cfg.WebPushConfigured() {
		return false, false, "push not configured: VAPID keys or WEB_PUSH_SUBJECT missing"
	}
	storedVapid := fmt.Sprint(sub["vapidPublicKey"])
	if storedVapid != "" && storedVapid != w.cfg.VAPIDPublicKey {
		return false, false, "push subscription was made with different VAPID keys"
	}
	var payload map[string]any
	var pushBody []byte
	if json.Unmarshal(rawPayload, &payload) == nil {
		body := map[string]any{
			"title": payload["subject"],
			"body":  payload["text"],
			"url":   payload["url"],
			"type":  payload["type"],
		}
		pushBody, _ = json.Marshal(body)
	} else {
		pushBody = rawPayload
	}
	if len(pushBody) > pushMaxPlaintextBytes {
		pushBody = pushBody[:pushMaxPlaintextBytes]
	}
	endpoint := fmt.Sprint(sub["endpoint"])
	p256dh := fmt.Sprint(sub["p256dh"])
	authSecret := fmt.Sprint(sub["auth"])
	encrypted, err := encryptPushPayload(pushBody, p256dh, authSecret)
	if err != nil {
		return false, false, err.Error()
	}
	authHeader, err := vapidAuthorization(endpoint, w.cfg.VAPIDPublicKey, w.cfg.VAPIDPrivateKey, w.cfg.WebPushSubject)
	if err != nil {
		return false, false, err.Error()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encrypted))
	if err != nil {
		return false, false, err.Error()
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", authHeader)
	res, err := w.http.Do(req)
	if err != nil {
		return false, true, err.Error()
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, 1024))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return true, false, ""
	}
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		_ = w.st.DeletePushSubscriptionByIDGlobal(ctx, subID)
		return false, false, fmt.Sprintf("push HTTP %d (subscription removed)", res.StatusCode)
	}
	retryable := res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500
	return false, retryable, fmt.Sprintf("push HTTP %d: %s", res.StatusCode, truncate(strings.TrimSpace(string(respBody)), 200))
}
