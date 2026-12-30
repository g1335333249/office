package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

type app struct {
	updates      releaseStore
	db           *sql.DB
	cache        *redis.Client
	origin, data string
	hub          hub
	limits       sync.Mutex
	attempts     map[string]int
}
type user struct {
	Department int    `json:"department"`
	Listed     bool   `json:"listed"`
	Avatar     int    `json:"avatar"`
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Username   string `json:"username"`
	Admin      bool   `json:"admin"`
	Enabled    bool   `json:"enabled"`
	Online     bool   `json:"online"`
}
type handler func(http.ResponseWriter, *http.Request, user)

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "health" {
		r, e := http.Get("http://127.0.0.1:8080/healthz")
		if e != nil || r.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	a := &app{origin: strings.TrimSuffix(os.Getenv("PUBLIC_ORIGIN"), "/"), data: env("DATA_DIR", "/data"), attempts: map[string]int{}}
	u, err := url.Parse(a.origin)
	if err != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
		log.Fatal("PUBLIC_ORIGIN must be the exact external origin")
	}
	check(os.MkdirAll(filepath.Join(a.data, "images"), 0750))
	cfg := mysql.NewConfig()
	cfg.User = env("MYSQL_USER", "lanchat")
	cfg.Passwd = os.Getenv("MYSQL_PASSWORD")
	cfg.DBName = env("MYSQL_DATABASE", "lanchat")
	cfg.Net = "tcp"
	cfg.Addr = env("MYSQL_ADDR", "127.0.0.1:3306")
	cfg.Timeout = 5 * time.Second
	cfg.ReadTimeout = 15 * time.Second
	cfg.WriteTimeout = 15 * time.Second
	cfg.TLSConfig = os.Getenv("MYSQL_TLS")
	check(cfg.Apply(mysql.Charset("utf8mb4", "")))
	conn, err := mysql.NewConnector(cfg)
	check(err)
	a.db = sql.OpenDB(conn)
	a.db.SetMaxOpenConns(16)
	a.db.SetMaxIdleConns(4)
	a.db.SetConnMaxLifetime(4 * time.Minute)
	check(initSchema(cfg))
	check(a.loadRelease())
	var count int
	check(a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count))
	if count == 0 {
		check(a.addUser("admin", "管理员", os.Getenv("ADMIN_PASSWORD"), true, 0))
	}
	if addr := os.Getenv("REDIS_ADDR"); addr != "" {
		a.cache = redis.NewClient(&redis.Options{Addr: addr, Username: os.Getenv("REDIS_USER"), Password: os.Getenv("REDIS_PASSWORD"), MaxRetries: -1})
		check(a.cache.Ping(context.Background()).Err())
	}
	go func() {
		for range time.Tick(time.Minute) {
			a.limits.Lock()
			clear(a.attempts)
			a.limits.Unlock()
			if _, e := a.db.Exec("DELETE FROM sessions WHERE expires<=UTC_TIMESTAMP()"); e != nil {
				log.Print(e)
			}
		}
	}()
	go a.sample()
	srv := &http.Server{Addr: ":8080", Handler: a.routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 90 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 16384}
	log.Println("LanChat", a.origin)
	check(srv.ListenAndServe())
}
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if failed(w, a.db.PingContext(r.Context())) {
			return
		}
		out(w, true)
	})
	mux.HandleFunc("GET /api/version", a.versionInfo)
	mux.HandleFunc("GET /api/update/windows", a.manifest)
	mux.HandleFunc("POST /api/login", a.login)
	for path, h := range map[string]handler{
		"POST /api/admin/release": a.publish,
		"GET /api/departments":    a.departments, "POST /api/admin/department": a.editDepartment,
		"POST /api/admin/update": a.editUser, "GET /api/avatar/{id}": a.avatar, "POST /api/avatar/{id}": a.avatar,
		"POST /api/mixed/{id}":  a.mixed,
		"POST /api/recall/{id}": a.recall, "POST /api/edit/{id}": a.edit,
		"POST /api/forward": a.forward, "GET /api/preview/{id}": a.sourcePreview,
		"GET /api/groups/{id}": a.groupInfo, "POST /api/groups": a.groupChange,
		"GET /api/readers/{id}": a.readers,
		"GET /api/me":           func(w http.ResponseWriter, r *http.Request, u user) { out(w, u) },
		"POST /api/logout":      a.logout, "GET /api/people": a.people, "GET /api/chat/{id}": a.history,
		"POST /api/reaction": a.react, "POST /api/send": a.send, "POST /api/image/{id}": a.upload, "GET /api/image/{id}": a.image,
		"POST /api/read": a.read, "GET /api/ws": a.socket,
		"GET /api/admin": a.dashboard, "POST /api/admin/create": a.create, "POST /api/admin/toggle": a.toggle,
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			u, err := a.current(r)
			if errors.Is(err, sql.ErrNoRows) {
				reject(w, 401, "请重新登录")
				return
			}
			if failed(w, err) {
				return
			}
			if strings.Contains(path, "/admin") && !u.Admin {
				reject(w, 403, "需要管理员权限")
				return
			}
			h(w, r, u)
		})
	}
	mux.HandleFunc("/api/", http.NotFound)
	mux.Handle("/", http.FileServer(http.Dir(env("WEB_DIR", "/web"))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; connect-src 'self' ws: wss:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "private, no-store")
			if r.URL.Path != "/api/version" && r.URL.Path != "/api/update/windows" && r.URL.Path != "/api/logout" && a.updates.current.Load().blocks(clientVersion(r)) {
				reject(w, 426, "请更新 Windows 客户端后继续使用")
				return
			}
		}
		if (r.Method != "GET" && r.Method != "HEAD" || r.URL.Path == "/api/ws") && r.Header.Get("Origin") != a.origin {
			reject(w, 403, "访问地址与 PUBLIC_ORIGIN 不匹配")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func out(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func reject(w http.ResponseWriter, n int, msg string) { http.Error(w, msg, n) }
func failed(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	log.Print(err)
	reject(w, 500, "操作失败，请稍后重试")
	return true
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768)).Decode(v) != nil {
		reject(w, 400, "请求数据无效")
		return false
	}
	return true
}
func random() string         { return hex.EncodeToString([]byte(rand.Text())) }
func digest(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }
func token(r *http.Request) []byte {
	c, e := r.Cookie("lan_session")
	if e != nil {
		return nil
	}
	return digest(c.Value)
}

const cols = "u.id,u.display_name,u.username,u.is_admin,u.enabled,COALESCE(u.department_id,0),u.listed,u.avatar_version"

func (a *app) current(r *http.Request) (u user, err error) {
	err = a.db.QueryRow("SELECT "+cols+" FROM users u JOIN sessions s ON u.id=s.user_id WHERE s.token=? AND s.expires>UTC_TIMESTAMP() AND u.enabled", token(r)).Scan(&u.ID, &u.Name, &u.Username, &u.Admin, &u.Enabled, &u.Department, &u.Listed, &u.Avatar)
	return
}

var valid = regexp.MustCompile(`^[a-zA-Z0-9_.-]{2,40}$`)

func (a *app) addUser(login, name, pw string, admin bool, dept int) error {
	if !valid.MatchString(login) || strings.TrimSpace(name) == "" || len([]rune(name)) > 60 || len(pw) < 10 || len(pw) > 72 {
		return errors.New("用户名需为 2–40 位字母、数字、点、下划线或短横线，姓名 1–60 字，密码 10–72 字节")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = a.db.Exec("INSERT INTO users(username,display_name,password_hash,is_admin,department_id) VALUES(?,?,?,?,NULLIF(?,0))", login, name, hash, admin, dept)
	if err != nil {
		return errors.New("账号重复或无法创建")
	}
	return nil
}
func (a *app) allow(ip, login string) bool {
	key := "lanchat:login:" + ip + ":" + strings.ToLower(login)
	if a.cache != nil {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		n, e := a.cache.Eval(ctx, `local n=redis.call("INCR",KEYS[1]); if n==1 then redis.call("EXPIRE",KEYS[1],60) end; return n`, []string{key}).Int()
		if e == nil {
			return n <= 10
		}
	}
	a.limits.Lock()
	defer a.limits.Unlock()
	if len(a.attempts) > 10000 {
		return false
	}
	a.attempts[key]++
	return a.attempts[key] <= 10
}

type credentials struct {
	Username, Name, Password string
	Department               int
}

func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !valid.MatchString(in.Username) || !a.allow(ip, in.Username) {
		reject(w, 429, "账号格式错误或尝试过于频繁")
		return
	}
	var hash []byte
	var id int
	err := a.db.QueryRow("SELECT id,password_hash FROM users WHERE username=? AND enabled", in.Username).Scan(&id, &hash)
	if err != nil || len(in.Password) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil {
		reject(w, 401, "账号或密码错误")
		return
	}
	s := random()
	_, err = a.db.Exec("INSERT INTO sessions VALUES(?,?,UTC_TIMESTAMP()+INTERVAL 7 DAY)", digest(s), id)
	if failed(w, err) {
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "lan_session", Path: "/", Value: s, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: strings.HasPrefix(a.origin, "https:"), MaxAge: 604800})
	out(w, true)
}
func (a *app) logout(w http.ResponseWriter, r *http.Request, u user) {
	t := token(r)
	_, err := a.db.Exec("DELETE FROM sessions WHERE token=?", t)
	if failed(w, err) {
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "lan_session", Path: "/", MaxAge: -1, HttpOnly: true})
	a.hub.drop(u.ID, t)
	out(w, true)
}
func (a *app) create(w http.ResponseWriter, r *http.Request, u user) {
	var c credentials
	if !decode(w, r, &c) {
		return
	}
	if err := a.addUser(c.Username, c.Name, c.Password, false, c.Department); err != nil {
		reject(w, 400, err.Error())
		return
	}
	a.hub.emit(0, event{Type: "sync"})
	out(w, true)
}
func (a *app) toggle(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		ID      int
		Enabled bool
	}
	if !decode(w, r, &in) {
		return
	}
	tx, err := a.db.Begin()
	if failed(w, err) {
		return
	}
	defer tx.Rollback()
	result, err := tx.Exec("UPDATE users SET enabled=? WHERE id=? AND NOT is_admin", in.Enabled, in.ID)
	if failed(w, err) {
		return
	}
	if n, _ := result.RowsAffected(); n != 1 {
		reject(w, 400, "无法修改账号状态")
		return
	}
	if !in.Enabled {
		_, err = tx.Exec("DELETE FROM sessions WHERE user_id=?", in.ID)
		if failed(w, err) {
			return
		}
	}
	if failed(w, tx.Commit()) {
		return
	}
	if !in.Enabled {
		a.hub.drop(in.ID, nil)
	}
	a.hub.emit(0, event{Type: "sync"})
	out(w, true)
}
