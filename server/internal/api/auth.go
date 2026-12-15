package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/EvansLeeSin/OpenPlayer/server/internal/source/openlist"
)

// Sessions: the app (and the /debug page) logs in once with the OpenList
// account configured on the server; the server verifies it against OpenList
// and hands out a long-lived random token. Only its hash is stored.
// The static API token (data/api_token) keeps working for scripts.

const sessionCookie = "op_session"

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func newToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// bearer extracts the credential from header, cookie or ?token=.
func bearer(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
	}
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		return c.Value
	}
	return r.URL.Query().Get("token")
}

func (s *Server) validToken(r *http.Request, t string) bool {
	if t == "" {
		return false
	}
	if s.Token != "" && subtle.ConstantTimeCompare([]byte(t), []byte(s.Token)) == 1 {
		return true
	}
	h := hashToken(t)
	var last string
	if err := s.Store.DB.QueryRowContext(r.Context(), "SELECT last_used FROM session WHERE token_hash=?", h).Scan(&last); err != nil {
		return false
	}
	// Touch at most once an hour to avoid a write per request.
	if lt, err := time.Parse(time.RFC3339, last); err != nil || time.Since(lt) > time.Hour {
		s.Store.DB.ExecContext(r.Context(), "UPDATE session SET last_used=? WHERE token_hash=?", time.Now().UTC().Format(time.RFC3339), h)
	}
	return true
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.validToken(r, bearer(r)) {
			if strings.HasPrefix(r.URL.Path, "/debug") {
				http.Redirect(w, r, "/login?next=/debug", http.StatusSeeOther)
				return
			}
			writeError(w, http.StatusUnauthorized, "unauthorized", "请先用 OpenList 账号登录。")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// limiter blocks an address after repeated failed logins.
type limiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

func (l *limiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-10 * time.Minute)
	var keep []time.Time
	for _, t := range l.fails[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.fails[ip] = keep
	return len(keep) >= 5
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[ip] = append(l.fails[ip], time.Now())
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

var errBadLogin = errors.New("bad login")

// login verifies the OpenList account and creates a session.
func (s *Server) login(r *http.Request, username, password, device string) (string, error) {
	if err := s.OpenList.VerifyLogin(r.Context(), strings.TrimSpace(username), password); err != nil {
		if errors.Is(err, openlist.ErrBadLogin) {
			return "", errBadLogin
		}
		return "", err // OpenList unreachable
	}
	tok := newToken()
	now := time.Now().UTC().Format(time.RFC3339)
	if len(device) > 100 {
		device = device[:100]
	}
	_, err := s.Store.DB.ExecContext(r.Context(), "INSERT INTO session(token_hash, device, created_at, last_used) VALUES(?,?,?,?)", hashToken(tok), device, now, now)
	return tok, err
}

func (s *Server) apiLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.limit.blocked(ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "登录失败次数太多，10 分钟后再试。")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Device   string `json:"device"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求内容不是有效的 JSON")
		return
	}
	tok, err := s.login(r, body.Username, body.Password, body.Device)
	switch {
	case errors.Is(err, errBadLogin):
		s.limit.fail(ip)
		writeError(w, http.StatusUnauthorized, "bad_login", "账号或密码不对。用服务端配置的 OpenList 账号登录。")
	case err != nil:
		writeError(w, http.StatusBadGateway, "openlist_unreachable", "服务端连不上 OpenList，暂时无法验证账号："+err.Error())
	default:
		writeJSON(w, http.StatusOK, map[string]string{"token": tok})
	}
}

func (s *Server) apiLogout(w http.ResponseWriter, r *http.Request) {
	if t := bearer(r); t != "" {
		s.Store.DB.ExecContext(r.Context(), "DELETE FROM session WHERE token_hash=?", hashToken(t))
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	next := r.URL.Query().Get("next")
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		next = "/debug"
	}
	msg := ""
	if r.Method == http.MethodPost {
		ip := clientIP(r)
		if s.limit.blocked(ip) {
			msg = "登录失败次数太多，10 分钟后再试。"
		} else {
			tok, err := s.login(r, r.FormValue("username"), r.FormValue("password"), "浏览器 "+r.UserAgent())
			switch {
			case errors.Is(err, errBadLogin):
				s.limit.fail(ip)
				msg = "账号或密码不对。"
			case err != nil:
				msg = "服务端连不上 OpenList：" + err.Error()
			default:
				http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true,
					SameSite: http.SameSiteLaxMode, MaxAge: 365 * 24 * 3600})
				http.Redirect(w, r, next, http.StatusSeeOther)
				return
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	loginTmpl.Execute(w, map[string]string{"Next": next, "Msg": msg})
}

var loginTmpl = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>登录 OpenPlayer</title>
<style>
body{background:#000;color:#ECE6DA;font:15px/1.5 "Noto Sans SC",sans-serif;display:grid;place-items:center;min-height:100vh;margin:0}
form{width:min(340px,86vw)} h1{font:700 24px "Noto Serif SC",serif;margin:0 0 6px} p{color:#8C867B;margin:0 0 24px}
label{display:block;font-size:13px;color:#8C867B;margin:14px 0 6px}
input{width:100%;box-sizing:border-box;background:#16140F;border:1px solid #2B2822;color:#ECE6DA;padding:12px;border-radius:6px;font:inherit}
input:focus{outline:2px solid #ECE6DA;outline-offset:1px}
button{margin-top:24px;width:100%;padding:13px;border:0;border-radius:999px;background:#ECE6DA;color:#000;font:600 15px inherit;cursor:pointer}
.err{color:#E5806B;margin-top:16px}
</style></head><body>
<form method="post" action="/login?next={{.Next}}">
<h1>登录 OpenPlayer</h1><p>用服务端配置的 OpenList 账号登录。</p>
<label for="u">账号</label><input id="u" name="username" autocomplete="username" required autofocus>
<label for="p">密码</label><input id="p" name="password" type="password" autocomplete="current-password" required>
{{if .Msg}}<div class="err">{{.Msg}}</div>{{end}}
<button type="submit">登录</button>
</form></body></html>`))
