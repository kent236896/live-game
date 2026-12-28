package admin

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	p "livegame/internal/platform"
)

const (
	RoleViewer = "viewer"
	RoleEditor = "editor"
)

// User 来自服务端管理员配置文件。
type User struct {
	Name         string            `json:"name"`
	PasswordHash string            `json:"password_hash"`
	Owner        bool              `json:"owner"`
	Apps         map[string]string `json:"apps"`
}

func (u User) CanView(app string) bool {
	r := u.Apps[app]
	return u.Owner || r == RoleViewer || r == RoleEditor
}

func (u User) CanEdit(app string) bool { return u.Owner || u.Apps[app] == RoleEditor }

func HashPassword(pw string) (string, error) {
	if len(pw) < 12 || len(pw) > 72 {
		return "", errors.New("密码长度须为 12 至 72 字节")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(h), err
}

func LoadUsers(path string) ([]User, error) {
	if path == "" {
		return nil, errors.New("缺少 ADMIN_USERS_FILE")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("无法读取 ADMIN_USERS_FILE")
	}
	var users []User
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&users) != nil {
		return nil, errors.New("ADMIN_USERS_FILE 格式无效")
	}
	return users, nil
}

type session struct {
	user    string
	csrf    string
	expires time.Time
}

type attempts struct {
	count int
	until time.Time
}

type auth struct {
	users map[string]User
	dummy []byte
	now   func() time.Time
	ttl   time.Duration

	mu       sync.Mutex
	sessions map[string]session
	failures map[string]attempts
}

func newAuth(users []User, now func() time.Time) (*auth, error) {
	if len(users) == 0 {
		return nil, errors.New("至少配置一个管理员")
	}
	a := &auth{users: map[string]User{}, now: now, ttl: 8 * time.Hour, sessions: map[string]session{}, failures: map[string]attempts{}}
	cost := bcrypt.DefaultCost
	for _, u := range users {
		if !p.ID.MatchString(u.Name) {
			return nil, errors.New("管理员名称无效")
		}
		if _, dup := a.users[u.Name]; dup {
			return nil, fmt.Errorf("管理员 %s 重复", u.Name)
		}
		c, err := bcrypt.Cost([]byte(u.PasswordHash))
		if err != nil {
			return nil, fmt.Errorf("管理员 %s 的密码摘要无效", u.Name)
		}
		cost = c
		for app, role := range u.Apps {
			if !p.ID.MatchString(app) || (role != RoleViewer && role != RoleEditor) {
				return nil, fmt.Errorf("管理员 %s 的应用授权无效", u.Name)
			}
		}
		a.users[u.Name] = u
	}
	a.dummy, _ = bcrypt.GenerateFromPassword([]byte(randomHex(16)), cost)
	return a, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

var errThrottled = errors.New("登录尝试过多，请稍后再试")

func (a *auth) login(name, pw string) (string, session, error) {
	now := a.now()
	key := name
	if _, ok := a.users[name]; !ok {
		key = ""
	}
	a.mu.Lock()
	f := a.failures[key]
	if f.count >= 5 && now.Before(f.until) {
		a.mu.Unlock()
		return "", session{}, errThrottled
	}
	a.mu.Unlock()

	u, ok := a.users[name]
	hash := a.dummy
	if ok {
		hash = []byte(u.PasswordHash)
	}
	err := bcrypt.CompareHashAndPassword(hash, []byte(pw))
	a.mu.Lock()
	defer a.mu.Unlock()
	if !ok || err != nil {
		f := a.failures[key]
		if !now.Before(f.until) {
			f = attempts{}
		}
		f.count++
		f.until = now.Add(5 * time.Minute)
		a.failures[key] = f
		return "", session{}, ErrUnauthorized
	}
	delete(a.failures, key)
	for k, s := range a.sessions {
		if !now.Before(s.expires) {
			delete(a.sessions, k)
		}
	}
	token := randomHex(32)
	s := session{user: name, csrf: randomHex(16), expires: now.Add(a.ttl)}
	a.sessions[hashToken(token)] = s
	return token, s, nil
}

func (a *auth) lookup(token string) (User, session, bool) {
	if token == "" {
		return User{}, session{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	k := hashToken(token)
	s, ok := a.sessions[k]
	if !ok {
		return User{}, session{}, false
	}
	if !a.now().Before(s.expires) {
		delete(a.sessions, k)
		return User{}, session{}, false
	}
	return a.users[s.user], s, true
}

func (a *auth) logout(token string) {
	a.mu.Lock()
	delete(a.sessions, hashToken(token))
	a.mu.Unlock()
}
