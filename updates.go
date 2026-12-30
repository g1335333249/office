package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Set by the release workflow at build time.
var serverVersion = "0.5.0"

type release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Force   bool   `json:"force"`
	Server  string `json:"server"`
}
type releaseStore struct {
	write   sync.Mutex
	current atomic.Pointer[release]
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})\.(0|[1-9][0-9]{0,4})$`)

func parseVersion(s string) ([3]int, bool) {
	var result [3]int
	if !versionPattern.MatchString(s) {
		return result, false
	}
	for i, x := range strings.Split(s, ".") {
		result[i], _ = strconv.Atoi(x)
		if result[i] > 65535 {
			return result, false
		}
	}
	return result, true
}
func older(current, required string) bool {
	c, ok := parseVersion(current)
	if !ok {
		return true
	}
	v, ok := parseVersion(required)
	if !ok {
		return false
	}
	for i := range v {
		if c[i] != v[i] {
			return c[i] < v[i]
		}
	}
	return false
}
func (p *release) blocks(client string) bool {
	return p != nil && p.Force && client != "" && older(client, p.Version)
}
func clientVersion(r *http.Request) string {
	for _, item := range strings.Fields(r.UserAgent()) {
		if v, ok := strings.CutPrefix(item, "LanChatDesktop/"); ok {
			if v == "" {
				return "invalid"
			}
			return v
		}
	}
	if v := r.Header.Get("X-LanChat-Version"); v != "" {
		return v
	}
	if r.URL.Path == "/api/ws" {
		return r.URL.Query().Get("windows")
	}
	return ""
}
func (a *app) loadRelease() error {
	p := release{Server: serverVersion}
	if err := a.db.QueryRow("SELECT version,download_url,mandatory FROM windows_release WHERE id=1").Scan(&p.Version, &p.URL, &p.Force); err != nil {
		return err
	}
	a.updates.current.Store(&p)
	return nil
}
func validInstaller(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 2048 && u.Hostname() != "" && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && u.Fragment == "" && strings.HasSuffix(strings.ToLower(u.Path), ".exe")
}
func (a *app) publish(w http.ResponseWriter, r *http.Request, u user) {
	var p release
	if !decode(w, r, &p) {
		return
	}
	p.Version = strings.TrimPrefix(strings.TrimSpace(p.Version), "v")
	p.URL = strings.TrimSpace(p.URL)
	p.Server = serverVersion
	if p.Version != "" || p.URL != "" || p.Force {
		if _, ok := parseVersion(p.Version); !ok || p.Version == "0.0.0" || !validInstaller(p.URL) {
			reject(w, 400, "请输入三段数字版本号和以 .exe 结尾的 HTTP 或 HTTPS 安装包直链")
			return
		}
	}
	a.updates.write.Lock()
	defer a.updates.write.Unlock()
	_, err := a.db.Exec("UPDATE windows_release SET version=?,download_url=?,mandatory=?,changed_at=UTC_TIMESTAMP() WHERE id=1", p.Version, p.URL, p.Force)
	if failed(w, err) {
		return
	}
	a.updates.current.Store(&p)
	a.hub.emit(0, event{Type: "release"})
	a.hub.RLock()
	for c := range a.hub.clients {
		if p.blocks(c.version) {
			c.conn.Close()
		}
	}
	a.hub.RUnlock()
	out(w, p)
}
func (a *app) versionInfo(w http.ResponseWriter, r *http.Request) {
	out(w, a.updates.current.Load())
}
func (a *app) manifest(w http.ResponseWriter, r *http.Request) {
	p := a.updates.current.Load()
	if p.Version == "" {
		w.WriteHeader(204)
		return
	}
	// The client obtains the detached signature directly from the package host.
	out(w, map[string]string{"version": p.Version, "url": p.URL, "signature": ""})
}
