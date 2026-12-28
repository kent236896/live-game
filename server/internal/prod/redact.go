package prod

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"regexp"
)

var (
	bearerRe = regexp.MustCompile(`(?i)(bearer\s+)[^\s"',]+`)
	kvRe     = regexp.MustCompile(`(?i)((?:token|secret|password|passwd|signature|authorization)["']?\s*[:=]\s*["']?)[^\s"',&}]+`)
	dsnRe    = regexp.MustCompile(`([A-Za-z0-9_.-]+):[^@\s/]+@tcp\(`)
)

// Redact 去除日志中的凭据。
func Redact(s string) string {
	s = bearerRe.ReplaceAllString(s, "${1}[redacted]")
	s = kvRe.ReplaceAllString(s, "${1}[redacted]")
	return dsnRe.ReplaceAllString(s, "${1}:[redacted]@tcp(")
}

type redactingWriter struct{ w io.Writer }

func RedactingWriter(w io.Writer) io.Writer { return redactingWriter{w} }

func (r redactingWriter) Write(b []byte) (int, error) {
	if _, err := io.WriteString(r.w, Redact(string(b))); err != nil {
		return 0, err
	}
	return len(b), nil
}

// Mask 用短摘要代替平台标识写入日志。
func Mask(v string) string {
	if v == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:4])
}
