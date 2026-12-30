package main

import (
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type resources struct {
	CPU  float64 `json:"cpu"`
	RSS  uint64  `json:"rss"`
	Heap uint64  `json:"heap"`
	Rx   uint64  `json:"rx"`
	Tx   uint64  `json:"tx"`
}

var latest atomic.Value

func number(s string) uint64 { v, _ := strconv.ParseUint(s, 10, 64); return v }
func sampleOS() (resources, float64) {
	var m resources
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	m.Heap = mem.HeapAlloc
	var usage syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &usage)
	cpu := float64(usage.Utime.Nano()+usage.Stime.Nano()) / 1e9
	data, _ := os.ReadFile("/proc/self/statm")
	if fields := strings.Fields(string(data)); len(fields) > 1 {
		m.RSS = number(fields[1]) * uint64(os.Getpagesize())
	}
	data, _ = os.ReadFile("/proc/net/dev")
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 10 && strings.HasSuffix(fields[0], ":") && fields[0] != "lo:" {
			m.Rx += number(fields[1])
			m.Tx += number(fields[9])
		}
	}
	return m, cpu
}
func (a *app) sample() {
	m, prev := sampleOS()
	latest.Store(m)
	start := time.Now()
	for range time.Tick(2 * time.Second) {
		m, cpu := sampleOS()
		m.CPU = (cpu - prev) * 100 / time.Since(start).Seconds()
		prev = cpu
		start = time.Now()
		latest.Store(m)
	}
}
func (a *app) dashboard(w http.ResponseWriter, r *http.Request, u user) {
	online := a.hub.online()
	rows, err := a.db.Query("SELECT " + cols + " FROM users u ORDER BY u.id")
	if failed(w, err) {
		return
	}
	defer rows.Close()
	users := []user{}
	for rows.Next() {
		var p user
		if failed(w, rows.Scan(&p.ID, &p.Name, &p.Username, &p.Admin, &p.Enabled, &p.Department, &p.Listed, &p.Avatar)) {
			return
		}
		p.Online = online[p.ID]
		users = append(users, p)
	}
	if failed(w, rows.Err()) {
		return
	}
	var total, images, dbSize int64
	if failed(w, a.db.QueryRow("SELECT COUNT(*),COALESCE(SUM(IF(kind IN ('image','mixed'),size,0)),0) FROM messages").Scan(&total, &images)) {
		return
	}
	if failed(w, a.db.QueryRow("SELECT COALESCE(SUM(data_length+index_length),0) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name IN ('users','departments','windows_release','sessions','conversations','members','messages','message_reactions','receipts','lanchat_migrations')").Scan(&dbSize)) {
		return
	}
	a.hub.RLock()
	sockets := len(a.hub.clients)
	a.hub.RUnlock()
	out(w, map[string]any{"users": users, "online": len(online), "sockets": sockets, "messages": total, "images": images, "db": dbSize, "connections": a.db.Stats().OpenConnections, "resources": latest.Load(), "redis": a.cache != nil})
}
