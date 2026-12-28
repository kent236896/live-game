package admin

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	p "livegame/internal/platform"
)

const cookieName = "lg_admin"

func (s *Service) Routes() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(func(c *gin.Context) {
		if len(s.hosts) > 0 && !contains(s.hosts, c.Request.Host) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		if o := c.GetHeader("Origin"); o != "" && !contains(s.origins, o) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Next()
	})
	api := r.Group("/admin/api")
	api.POST("/login", s.login)

	authed := api.Group("", s.requireAuth)
	authed.GET("/me", func(c *gin.Context) { c.JSON(200, me(user(c), c.MustGet("session").(session).csrf)) })
	authed.POST("/logout", s.logout)
	authed.GET("/games", func(c *gin.Context) { c.JSON(200, gin.H{"items": s.catalog.List()}) })
	authed.GET("/apps", func(c *gin.Context) {
		items, err := s.ListApps(c.Request.Context(), user(c))
		reply(c, gin.H{"items": items}, err)
	})
	authed.POST("/apps", func(c *gin.Context) {
		u := user(c)
		if !u.Owner {
			s.deny(c, "", "app.create")
			return
		}
		var in AppInput
		if !bind(c, &in) {
			return
		}
		v, err := s.CreateApp(c.Request.Context(), u, in)
		reply(c, v, err)
	})

	app := authed.Group("/apps/:app", s.requireApp)
	app.PUT("", s.edit("app.update"), func(c *gin.Context) {
		var in AppInput
		if !bind(c, &in) {
			return
		}
		v, err := s.UpdateApp(c.Request.Context(), user(c), c.Param("app"), in)
		if errors.Is(err, ErrForbidden) {
			s.deny(c, c.Param("app"), "app.update")
			return
		}
		reply(c, v, err)
	})
	app.GET("/rooms", func(c *gin.Context) {
		items, ok, err := s.ListRooms(c.Request.Context(), c.Param("app"))
		reply(c, gin.H{"connected": ok, "items": items}, err)
	})
	app.GET("/rooms/:room", func(c *gin.Context) {
		v, err := s.GetRoom(c.Request.Context(), c.Param("app"), c.Param("room"))
		reply(c, v, err)
	})
	app.GET("/config", func(c *gin.Context) {
		v, err := s.GetConfig(c.Request.Context(), c.Param("app"))
		reply(c, v, err)
	})
	app.PUT("/config/draft", s.edit("config.draft"), func(c *gin.Context) {
		var in struct {
			Revision int64  `json:"revision"`
			Config   Config `json:"config"`
		}
		if !bind(c, &in) {
			return
		}
		reply(c, gin.H{"ok": true}, s.SaveDraft(c.Request.Context(), user(c), c.Param("app"), in.Revision, in.Config))
	})
	app.POST("/config/publish", s.edit("config.publish"), func(c *gin.Context) {
		var in PublishInput
		if !bind(c, &in) {
			return
		}
		v, err := s.Publish(c.Request.Context(), user(c), c.Param("app"), in)
		reply(c, gin.H{"version": v}, err)
	})
	app.POST("/config/rollback", s.edit("config.rollback"), func(c *gin.Context) {
		var in RollbackInput
		if !bind(c, &in) {
			return
		}
		v, err := s.Rollback(c.Request.Context(), user(c), c.Param("app"), in)
		reply(c, gin.H{"version": v}, err)
	})
	app.GET("/reviews", func(c *gin.Context) {
		items, ok, err := s.ListReviews(c.Request.Context(), c.Param("app"))
		reply(c, gin.H{"connected": ok, "items": items}, err)
	})
	app.POST("/reviews/:id/resolve", s.edit("review.resolve"), func(c *gin.Context) {
		var in ResolveInput
		if !bind(c, &in) {
			return
		}
		reply(c, gin.H{"ok": true}, s.ResolveReview(c.Request.Context(), user(c), c.Param("app"), c.Param("id"), in))
	})
	app.GET("/audits", func(c *gin.Context) {
		items, err := s.ListAudits(c.Request.Context(), c.Param("app"))
		reply(c, gin.H{"items": items}, err)
	})
	return r
}

func user(c *gin.Context) User { return c.MustGet("user").(User) }

func me(u User, csrf string) gin.H {
	return gin.H{"name": u.Name, "owner": u.Owner, "csrf": csrf}
}

func (s *Service) login(c *gin.Context) {
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if !bind(c, &in) {
		return
	}
	token, sess, err := s.auth.login(in.Name, in.Password)
	ctx := c.Request.Context()
	if err != nil {
		actor := "unknown"
		if _, ok := s.auth.users[in.Name]; ok {
			actor = in.Name
		}
		_ = s.record(ctx, actor, "auth.login", "", "", "denied", "")
		if errors.Is(err, errThrottled) {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "账号或密码错误"})
		return
	}
	if err := s.record(ctx, sess.user, "auth.login", "", "", "ok", ""); err != nil {
		s.auth.logout(token)
		reply(c, nil, err)
		return
	}
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: token, Path: "/admin/api", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: c.Request.TLS != nil, MaxAge: int(s.auth.ttl.Seconds())})
	c.JSON(200, me(s.auth.users[sess.user], sess.csrf))
}

func (s *Service) logout(c *gin.Context) {
	token, _ := c.Cookie(cookieName)
	s.auth.logout(token)
	_ = s.record(c.Request.Context(), user(c).Name, "auth.logout", "", "", "ok", "")
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Path: "/admin/api", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	c.JSON(200, gin.H{"ok": true})
}

func (s *Service) requireAuth(c *gin.Context) {
	token, _ := c.Cookie(cookieName)
	u, sess, ok := s.auth.lookup(token)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": ErrUnauthorized.Error()})
		return
	}
	if c.Request.Method != http.MethodGet && subtle.ConstantTimeCompare([]byte(c.GetHeader("X-CSRF-Token")), []byte(sess.csrf)) != 1 {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "请求校验失败"})
		return
	}
	c.Set("user", u)
	c.Set("session", sess)
	c.Next()
}

func (s *Service) requireApp(c *gin.Context) {
	alias := c.Param("app")
	if !p.ID.MatchString(alias) {
		c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": ErrNotFound.Error()})
		return
	}
	if !user(c).CanView(alias) {
		s.deny(c, alias, "app.access")
		return
	}
	if _, err := s.app(c.Request.Context(), alias); err != nil {
		reply(c, nil, err)
		c.Abort()
		return
	}
	c.Next()
}

func (s *Service) edit(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if alias := c.Param("app"); !user(c).CanEdit(alias) {
			s.deny(c, alias, action)
			return
		}
		c.Next()
	}
}

func (s *Service) deny(c *gin.Context, app, action string) {
	_ = s.record(c.Request.Context(), user(c).Name, action, app, c.Request.Method, "denied", "")
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": ErrForbidden.Error()})
}

func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	d := json.NewDecoder(c.Request.Body)
	d.DisallowUnknownFields()
	if c.ContentType() != "application/json" || d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "请求字段无效"})
		return false
	}
	return true
}

func reply(c *gin.Context, v any, err error) {
	if err == nil {
		c.JSON(200, v)
		return
	}
	code := http.StatusServiceUnavailable
	msg := "服务暂时不可用"
	switch {
	case errors.Is(err, ErrInvalid):
		code, msg = 400, err.Error()
	case errors.Is(err, ErrUnauthorized):
		code, msg = 401, err.Error()
	case errors.Is(err, ErrForbidden):
		code, msg = 403, err.Error()
	case errors.Is(err, ErrNotFound):
		code, msg = 404, err.Error()
	case errors.Is(err, ErrConflict), errors.Is(err, ErrDuplicate):
		code, msg = 409, err.Error()
	case errors.Is(err, ErrUnavailable):
		code, msg = 501, err.Error()
	default:
		log.Printf("后台请求失败 %T", err)
	}
	c.JSON(code, gin.H{"error": msg})
}
