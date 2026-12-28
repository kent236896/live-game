package douyin

import (
	"crypto/md5"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"sort"
	"strings"
)

var signHeaders = []string{"x-msg-type", "x-nonce-str", "x-roomid", "x-timestamp"}

func PushSignature(header map[string]string, body, secret string) string {
	keys := make([]string, 0, len(header))
	for k := range header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+header[k])
	}
	sum := md5.Sum([]byte(strings.Join(parts, "&") + body + secret))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func HeaderValue(h http.Header, key string) string {
	return h.Get(key)
}

func SignMap(h http.Header) map[string]string {
	out := make(map[string]string, len(signHeaders))
	for _, k := range signHeaders {
		out[k] = h.Get(k)
	}
	return out
}

func VerifyPushSignature(h http.Header, rawBody []byte, secret string) error {
	got := h.Get("x-signature")
	if got == "" || secret == "" {
		return ErrSignature
	}
	for _, k := range signHeaders {
		if h.Get(k) == "" {
			return ErrSignature
		}
	}
	want := PushSignature(SignMap(h), string(rawBody), secret)
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return ErrSignature
	}
	return nil
}
