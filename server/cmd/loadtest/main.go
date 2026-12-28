// loadtest 在独立测试库或内存存储上测量玩法服务的容量。
// 不读取 server/.env，不访问任何外部平台。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gorilla/websocket"
	p "livegame/internal/platform"
	"livegame/internal/storage"
	"livegame/internal/transport"
	"livegame/internal/wuxing"
)

type samples struct {
	mu sync.Mutex
	v  []float64
}

func (s *samples) add(x float64) {
	s.mu.Lock()
	s.v = append(s.v, x)
	s.mu.Unlock()
}
func (s *samples) dur(d time.Duration) { s.add(float64(d.Microseconds()) / 1000) }
func (s *samples) reset() {
	s.mu.Lock()
	s.v = nil
	s.mu.Unlock()
}

type Stat struct {
	N   int     `json:"n"`
	Avg float64 `json:"avg"`
	P50 float64 `json:"p50"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
	Max float64 `json:"max"`
}

func round(x float64) float64 { return math.Round(x*100) / 100 }

func (s *samples) stat() Stat {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.v) == 0 {
		return Stat{}
	}
	v := append([]float64(nil), s.v...)
	sort.Float64s(v)
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	at := func(q float64) float64 { return round(v[min(len(v)-1, int(q*float64(len(v))))]) }
	return Stat{len(v), round(sum / float64(len(v))), at(.5), at(.95), at(.99), round(v[len(v)-1])}
}

type Phase struct {
	Name        string         `json:"name"`
	Requests    int            `json:"requests"`
	Seconds     float64        `json:"seconds"`
	Throughput  float64        `json:"throughput_rps"`
	ErrorRate   float64        `json:"error_rate"`
	Errors      map[string]int `json:"errors,omitempty"`
	Retries     int            `json:"retries"`
	DoubleApply int            `json:"double_apply"`
	Latency     Stat           `json:"latency_ms"`
	Goja        Stat           `json:"goja_ms"`
	Lock        Stat           `json:"lock_ms"`
	Pool        Stat           `json:"pool_ms"`
	WS          Stat           `json:"ws_ms"`
	WSFrames    int64          `json:"ws_frames"`
	WSBytes     int64          `json:"ws_bytes"`
	Snapshot    int            `json:"snapshot_bytes"`
}

type Stage struct {
	Rooms      int     `json:"rooms"`
	Players    int     `json:"players_per_room"`
	Phases     []Phase `json:"phases"`
	TimerDrift Stat    `json:"timer_drift_ms"`
	Mismatch   int     `json:"score_mismatch"`
}

type Report struct {
	At      string  `json:"at"`
	Storage string  `json:"storage"`
	Redis   string  `json:"redis"`
	CPU     int     `json:"cpu"`
	Pool    int     `json:"pool"`
	Conc    int     `json:"conc_per_room"`
	Stages  []Stage `json:"stages"`
}

func main() {
	memory := flag.Bool("memory", false, "use in-memory storage")
	roomsFlag := flag.String("rooms", "1,10,50", "room counts")
	players := flag.Int("players", 400, "players per room")
	burst := flag.Int("burst", 40, "requests per room per phase")
	conc := flag.Int("conc", 4, "concurrent senders per room")
	out := flag.String("out", "", "report path")
	poolSize := flag.Int("pool", 12, "mysql connection pool size")
	drillBin := flag.String("drill", "", "mysql bin directory for migration and restore drill")
	flag.Parse()

	rep := Report{At: time.Now().Format(time.RFC3339), CPU: runtime.NumCPU(), Pool: *poolSize, Conc: *conc}
	var store *storage.Store
	if *memory {
		store = storage.Memory()
		rep.Storage, rep.Redis = "memory", "none"
	} else {
		cfg, err := testConfig(os.Getenv)
		if err != nil {
			log.Fatal(err)
		}
		rep.Storage, rep.Redis = "mysql:"+cfg.MySQLDB, "external"
		if cfg.RedisAddr == "" {
			mr, err := miniredis.Run()
			if err != nil {
				log.Fatal(err)
			}
			defer mr.Close()
			cfg.RedisAddr, rep.Redis = mr.Addr(), "miniredis"
		}
		if *drillBin != "" {
			if err := drill(cfg, *drillBin); err != nil {
				log.Fatal(err)
			}
			return
		}
		store, err = storage.Open(cfg)
		if err != nil {
			log.Fatal(err)
		}
		if err := store.Check(context.Background()); err != nil {
			log.Fatal(err)
		}
		if err := store.Migrate(); err != nil {
			log.Fatal(err)
		}
		if *poolSize != 12 {
			db, _ := store.MySQL()
			sqlDB, _ := db.DB()
			sqlDB.SetMaxOpenConns(*poolSize)
			sqlDB.SetMaxIdleConns(*poolSize)
		}
	}
	defer store.Close()

	h := newHarness(store, *players)
	defer h.close()
	for _, f := range strings.Split(*roomsFlag, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil || n < 1 {
			log.Fatal("rooms 参数无效")
		}
		st := h.stage(n, *burst, *conc)
		rep.Stages = append(rep.Stages, st)
		b, _ := json.Marshal(st)
		fmt.Println(string(b))
	}
	if *out != "" {
		b, _ := json.MarshalIndent(rep, "", "  ")
		if err := os.WriteFile(*out, b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// testConfig 只接受显式声明的独立测试库。
func testConfig(get func(string) string) (storage.Config, error) {
	cfg := storage.Config{
		MySQLAddr: get("LG_TEST_MYSQL_ADDR"), MySQLDB: get("LG_TEST_MYSQL_DB"),
		MySQLUser: get("LG_TEST_MYSQL_USER"), MySQLPassword: get("LG_TEST_MYSQL_PASSWORD"),
		RedisAddr: get("LG_TEST_REDIS_ADDR"), RedisPassword: get("LG_TEST_REDIS_PASSWORD"),
	}
	if cfg.MySQLAddr == "" || cfg.MySQLDB == "" || cfg.MySQLUser == "" {
		return cfg, errors.New("需要 LG_TEST_MYSQL_ADDR、LG_TEST_MYSQL_DB、LG_TEST_MYSQL_USER，或使用 -memory")
	}
	name := strings.ToLower(cfg.MySQLDB)
	if name == "live-game" || !strings.Contains(name, "test") || strings.Contains(name, "prod") {
		return cfg, errors.New("压测库名必须包含 test，且不能是开发库或正式库")
	}
	if cfg.MySQLAddr == "192.168.0.176:30306" || cfg.RedisAddr == "192.168.0.170:30379" {
		return cfg, errors.New("禁止对开发环境的 MySQL 或 Redis 实例压测")
	}
	if d := get("MYSQL_ADDR"); d != "" && d == cfg.MySQLAddr {
		return cfg, errors.New("压测实例不能与 MYSQL_ADDR 相同")
	}
	if d := get("REDIS_ADDR"); d != "" && d == cfg.RedisAddr {
		return cfg, errors.New("压测实例不能与 REDIS_ADDR 相同")
	}
	if cfg.RedisAddr != "" {
		n, err := strconv.Atoi(get("LG_TEST_REDIS_DB"))
		if err != nil || n < 0 {
			return cfg, errors.New("需要 LG_TEST_REDIS_DB")
		}
		cfg.RedisDB = n
	}
	return cfg, nil
}

type harness struct {
	store    *storage.Store
	srv      *http.Server
	addr     string
	client   *http.Client
	players  int
	template json.RawMessage
	run      string

	goja, lock, pool, drift samples
	realClock               atomic.Bool
}

const match = "seed-match"

func newHarness(store *storage.Store, players int) *harness {
	h := &harness{store: store, players: players, run: strconv.FormatInt(time.Now().UnixNano()%1e9, 36)}
	h.template = buildTemplate(players)
	store.OnLock = h.lock.dur
	store.OnPool = h.pool.dur
	engine := func(state json.RawMessage, c p.Command, dt int64) (p.Result, error) {
		if c.Kind == "start" && c.ID == match {
			return p.Result{State: h.template}, nil
		}
		if !h.realClock.Load() {
			dt = 0
		}
		t := time.Now()
		r, err := wuxing.Step(state, c, dt)
		h.goja.dur(time.Since(t))
		if !h.realClock.Load() {
			r.Wait = 0
		} else if r.Wait > 0 {
			r.Wait = 300
		}
		return r, err
	}
	svc := &transport.Service{Store: store, Apps: map[string]string{"arena": "wuxing"}, Engines: p.Registry{"wuxing": engine}, OnTick: h.drift.dur}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	h.addr = ln.Addr().String()
	routes := svc.Routes()
	h.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "127.0.0.1:8787"
		routes.ServeHTTP(w, r)
	})}
	go h.srv.Serve(ln)
	go svc.Timers(context.Background())
	h.client = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 512, MaxIdleConns: 512}}
	return h
}

func (h *harness) close() { h.srv.Close() }

var elements = []string{"火", "雷", "金", "风", "水", "土", "冰", "木"}

func uid(i int) string { return "u" + strconv.Itoa(i) }

func buildTemplate(players int) json.RawMessage {
	r, err := wuxing.Step(nil, p.Command{ID: match, Kind: "start", Rounds: 6, Boost: 10}, 0)
	if err != nil {
		log.Fatal(err)
	}
	state := r.State
	step := func(c p.Command) {
		c.Match, c.Round = match, 1
		r, err := wuxing.Step(state, c, 0)
		if err != nil {
			log.Fatal(r.Error, err)
		}
		state = r.State
	}
	for i := 0; i < players; i++ {
		side := []string{"红", "蓝"}[i%2]
		step(p.Command{ID: "j" + strconv.Itoa(i), Kind: "comment", UID: uid(i), Name: "观众" + strconv.Itoa(i), Text: side})
		step(p.Command{ID: "v" + strconv.Itoa(i), Kind: "comment", UID: uid(i), Name: "观众" + strconv.Itoa(i), Text: elements[(i%2)*4]})
	}
	return state
}

type packet struct {
	Room      p.Snapshot `json:"room"`
	Duplicate bool       `json:"duplicate"`
	Error     string     `json:"error"`
}

func (h *harness) send(room string, c p.Command) (packet, int, error) {
	b, _ := json.Marshal(c)
	resp, err := h.client.Post("http://"+h.addr+"/api/rooms/arena/"+room+"/events", "application/json", bytes.NewReader(b))
	if err != nil {
		return packet{}, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var pk packet
	_ = json.Unmarshal(body, &pk)
	return pk, resp.StatusCode, nil
}

type room struct {
	name string
	ws   *websocket.Conn
	mu   sync.Mutex
	sent map[int64]time.Time
	seen map[int64]time.Time
	// 期望的点赞与礼物累计
	likes map[string]int
	gifts map[string]int
}

func (h *harness) stage(n, burst, conc int) Stage {
	st := Stage{Rooms: n, Players: h.players}
	rooms := make([]*room, n)
	var wsLat samples
	var frames, nbytes atomic.Int64
	for i := range rooms {
		r := &room{name: fmt.Sprintf("l%s-%d-%d", h.run, n, i), sent: map[int64]time.Time{}, seen: map[int64]time.Time{}, likes: map[string]int{}, gifts: map[string]int{}}
		if _, code, err := h.send(r.name, p.Command{ID: match, Kind: "start", Rounds: 6, Boost: 10}); err != nil || code != 200 {
			log.Fatal("初始化房间失败 ", code, err)
		}
		ws, _, err := websocket.DefaultDialer.Dial("ws://"+h.addr+"/api/rooms/arena/"+r.name+"/ws", nil)
		if err != nil {
			log.Fatal(err)
		}
		r.ws = ws
		go func() {
			for {
				_, b, err := ws.ReadMessage()
				if err != nil {
					return
				}
				now := time.Now()
				var pk struct {
					Room struct {
						Version int64 `json:"version"`
					} `json:"room"`
				}
				_ = json.Unmarshal(b, &pk)
				frames.Add(1)
				nbytes.Add(int64(len(b)))
				r.mu.Lock()
				if t, ok := r.sent[pk.Room.Version]; ok {
					wsLat.dur(now.Sub(t))
				} else {
					r.seen[pk.Room.Version] = now
				}
				r.mu.Unlock()
			}
		}()
		rooms[i] = r
	}
	defer func() {
		for _, r := range rooms {
			r.ws.Close()
		}
	}()

	kinds := []string{"revote", "like", "gift"}
	for pi, kind := range kinds {
		h.goja.reset()
		h.lock.reset()
		h.pool.reset()
		wsLat.reset()
		frames.Store(0)
		nbytes.Store(0)
		var lat samples
		var mu sync.Mutex
		errs := map[string]int{}
		var failed, retries, double atomic.Int64
		start := time.Now()
		var wg sync.WaitGroup
		for _, r := range rooms {
			jobs := make(chan int, burst)
			for j := 0; j < burst; j++ {
				jobs <- j
			}
			close(jobs)
			for w := 0; w < conc; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for j := range jobs {
						idx := (j * 7) % h.players
						c := p.Command{ID: fmt.Sprintf("p%d-%d", pi, j), Match: match, Round: 1, UID: uid(idx), Name: "观众" + strconv.Itoa(idx)}
						switch kind {
						case "revote":
							c.Kind, c.Text = "comment", elements[(idx%2)*4+1+j%3]
						case "like":
							c.Kind, c.Count = "like", 5
						case "gift":
							c.Kind, c.Text = "gift", "仙女棒"
						}
						t := time.Now()
						pk, code, err := h.send(r.name, c)
						lat.dur(time.Since(t))
						if err != nil || code != 200 {
							failed.Add(1)
							mu.Lock()
							key := strconv.Itoa(code) + " " + pk.Error
							if err != nil {
								key = "network"
							}
							errs[key]++
							mu.Unlock()
							continue
						}
						r.mu.Lock()
						r.sent[pk.Room.Version] = t
						if s, ok := r.seen[pk.Room.Version]; ok {
							wsLat.dur(s.Sub(t))
							delete(r.seen, pk.Room.Version)
						}
						switch kind {
						case "like":
							r.likes[c.UID] += c.Count
						case "gift":
							r.gifts[c.UID]++
						}
						r.mu.Unlock()
						if j%10 == 0 {
							retries.Add(1)
							again, code, err := h.send(r.name, c)
							if err == nil && code == 200 && !again.Duplicate {
								double.Add(1)
							}
						}
					}
				}()
			}
		}
		wg.Wait()
		secs := time.Since(start).Seconds()
		time.Sleep(200 * time.Millisecond)
		total := n * burst
		snap, _ := h.store.Get(context.Background(), "arena/wuxing/"+rooms[0].name)
		st.Phases = append(st.Phases, Phase{
			Name: kind, Requests: total, Seconds: round(secs), Throughput: round(float64(total) / secs),
			ErrorRate: math.Round(float64(failed.Load())/float64(total)*10000) / 10000, Errors: errs,
			Retries: int(retries.Load()), DoubleApply: int(double.Load()),
			Latency: lat.stat(), Goja: h.goja.stat(), Lock: h.lock.stat(), Pool: h.pool.stat(), WS: wsLat.stat(),
			WSFrames: frames.Load(), WSBytes: nbytes.Load(), Snapshot: len(snap.State),
		})
	}

	for _, r := range rooms {
		snap, err := h.store.Get(context.Background(), "arena/wuxing/"+r.name)
		if err != nil {
			log.Fatal(err)
		}
		var s struct {
			Players []struct {
				UID   string  `json:"uid"`
				Likes int     `json:"likes"`
				Score float64 `json:"score"`
			} `json:"players"`
		}
		_ = json.Unmarshal(snap.State, &s)
		for _, pl := range s.Players {
			want := float64(3 + r.likes[pl.UID] + 5*r.gifts[pl.UID])
			if pl.Likes != r.likes[pl.UID] || pl.Score != want {
				st.Mismatch++
			}
		}
	}

	// 定时器漂移：让每个房间在 300ms 后到期。
	h.drift.reset()
	h.realClock.Store(true)
	var wg sync.WaitGroup
	for _, r := range rooms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.send(r.name, p.Command{ID: "tickseed", Kind: "like", Count: 1, Match: match, Round: 1, UID: uid(0), Name: "观众0"})
		}()
	}
	wg.Wait()
	time.Sleep(4 * time.Second)
	st.TimerDrift = h.drift.stat()
	h.realClock.Store(false)
	// 清掉剩余的到期时间，避免影响下一阶段。
	for _, r := range rooms {
		h.send(r.name, p.Command{ID: "tickclear", Kind: "like", Count: 1, Match: match, Round: 1, UID: uid(0), Name: "观众0"})
	}
	return st
}
