package douyin

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const maxPushBody = 1 << 20

// Handler 处理独立于本地 /api/rooms/.../events 的官方推送回调。
// 默认不挂到本地模拟服务；测试通过 httptest 直接调用。
func (r *Registry) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/douyin/apps/", r.servePush)
	return mux
}

func (r *Registry) servePush(w http.ResponseWriter, req *http.Request) {
	if req.Method != http.MethodPost {
		http.Error(w, "method", http.StatusMethodNotAllowed)
		return
	}
	appID, ok := parseCallbackPath(req.URL.Path)
	if !ok {
		http.NotFound(w, req)
		return
	}
	if ct := req.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writePushError(w, http.StatusBadRequest, ErrPayload)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, req.Body, maxPushBody))
	if err != nil {
		writePushError(w, http.StatusBadRequest, ErrPayload)
		return
	}
	result, _, err := r.Ingest(PushRequest{AppID: appID, Header: req.Header, Body: body})
	if err != nil {
		writePushError(w, statusOf(err), err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"accepted":  result.Accepted,
		"duplicate": result.Duplicate,
	})
}

func parseCallbackPath(path string) (string, bool) {
	const prefix = "/douyin/apps/"
	const suffix = "/live_data"
	if !strings.HasPrefix(path, prefix) || !strings.HasSuffix(path, suffix) {
		return "", false
	}
	appID := strings.TrimSuffix(strings.TrimPrefix(path, prefix), suffix)
	if appID == "" || strings.Contains(appID, "/") {
		return "", false
	}
	return appID, true
}

// StatusOf 返回回调错误对应的 HTTP 状态码。
func StatusOf(err error) int { return statusOf(err) }

func statusOf(err error) int {
	switch {
	case errors.Is(err, ErrSignature):
		return http.StatusUnauthorized
	case errors.Is(err, ErrApp), errors.Is(err, ErrSession), errors.Is(err, ErrDisabled):
		return http.StatusForbidden
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	case errors.Is(err, ErrPayload), errors.Is(err, ErrConfig):
		return http.StatusBadRequest
	default:
		return http.StatusServiceUnavailable
	}
}

func writePushError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
