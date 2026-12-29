package main

import (
	"database/sql"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type person struct {
	user
	Unread int    `json:"unread"`
	Last   string `json:"last"`
	At     int64  `json:"at"`
}
type message struct {
	ID   int64  `json:"id"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Kind string `json:"kind"`
	Body string `json:"body"`
	Size int64  `json:"size"`
	At   int64  `json:"at"`
	Seen int64  `json:"seen"`
}

func dm(i, j int) string { return fmt.Sprintf("%d:%d", min(i, j), max(i, j)) }
func (a *app) people(w http.ResponseWriter, r *http.Request, u user) {
	rows, err := a.db.Query(`SELECT `+cols+`,
 (SELECT COUNT(*) FROM receipts r JOIN messages x ON r.message_id=x.id WHERE x.conversation_id=c.id AND r.user_id=? AND r.seen IS NULL),
 COALESCE(CASE m.kind WHEN 'image' THEN '[图片]' WHEN 'file' THEN CONCAT('[文件] ',m.body) ELSE LEFT(m.body,60) END,''),
 COALESCE(m.created,0)
 FROM users u LEFT JOIN conversations c ON c.dm_key=CONCAT(LEAST(?,u.id),':',GREATEST(?,u.id))
 LEFT JOIN messages m ON m.id=(SELECT MAX(id) FROM messages WHERE conversation_id=c.id)
 WHERE u.id<>? AND (u.enabled OR c.id IS NOT NULL) ORDER BY m.created DESC,u.id`, u.ID, u.ID, u.ID, u.ID)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	list := []person{}
	online := a.hub.online()
	for rows.Next() {
		var p person
		if failed(w, rows.Scan(&p.ID, &p.Name, &p.Username, &p.Admin, &p.Enabled, &p.Unread, &p.Last, &p.At)) {
			return
		}
		p.Online = online[p.ID]
		list = append(list, p)
	}
	if !failed(w, rows.Err()) {
		out(w, list)
	}
}
func pathID(r *http.Request) int { id, _ := strconv.Atoi(r.PathValue("id")); return id }
func (a *app) history(w http.ResponseWriter, r *http.Request, u user) {
	id := pathID(r)
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	if before <= 0 {
		before = 1<<63 - 1
	}
	rows, err := a.db.Query(`SELECT m.id,m.sender,r.user_id,m.kind,m.body,m.size,m.created,COALESCE(r.seen,0)
 FROM conversations c JOIN messages m ON m.conversation_id=c.id JOIN receipts r ON r.message_id=m.id
 WHERE c.dm_key=? AND m.id<? ORDER BY m.id DESC LIMIT 60`, dm(id, u.ID), before)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	ms := []message{}
	for rows.Next() {
		var m message
		if failed(w, rows.Scan(&m.ID, &m.From, &m.To, &m.Kind, &m.Body, &m.Size, &m.At, &m.Seen)) {
			return
		}
		ms = append(ms, m)
	}
	if !failed(w, rows.Err()) {
		out(w, ms)
	}
}
func (a *app) send(w http.ResponseWriter, r *http.Request, u user) {
	var in message
	if !decode(w, r, &in) {
		return
	}
	m := message{From: u.ID, To: in.To, Kind: in.Kind, Body: strings.TrimSpace(in.Body)}
	switch m.Kind {
	case "text":
		if m.Body == "" || len([]rune(m.Body)) > 4000 {
			reject(w, 400, "请发送 1–4000 字")
			return
		}
	case "file":
		if m.Body == "" || len([]rune(m.Body)) > 255 || strings.ContainsAny(m.Body, "/\\\x00\r\n") || in.Size < 1 || in.Size > 1<<40 {
			reject(w, 400, "文件名或大小无效")
			return
		}
		m.Size = in.Size
	default:
		reject(w, 400, "未知消息类型")
		return
	}
	a.save(w, m)
}
func (a *app) save(w http.ResponseWriter, m message) bool {
	if m.To <= 0 || m.To == m.From {
		reject(w, 400, "收件人无效")
		return false
	}
	tx, err := a.db.Begin()
	if failed(w, err) {
		return false
	}
	defer tx.Rollback()
	var enabled bool
	err = tx.QueryRow("SELECT enabled FROM users WHERE id=?", m.To).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !enabled {
		reject(w, 400, "账号不可用")
		return false
	}
	if failed(w, err) {
		return false
	}
	res, err := tx.Exec(`INSERT INTO conversations(kind,dm_key) VALUES('dm',?) ON DUPLICATE KEY UPDATE id=LAST_INSERT_ID(id)`, dm(m.From, m.To))
	if failed(w, err) {
		return false
	}
	cid, err := res.LastInsertId()
	if failed(w, err) {
		return false
	}
	_, err = tx.Exec("INSERT INTO members VALUES(?,?),(?,?) ON DUPLICATE KEY UPDATE user_id=user_id", cid, min(m.From, m.To), cid, max(m.From, m.To))
	if failed(w, err) {
		return false
	}
	m.At = time.Now().UnixMilli()
	res, err = tx.Exec("INSERT INTO messages(conversation_id,sender,kind,body,size,created) VALUES(?,?,?,?,?,?)", cid, m.From, m.Kind, m.Body, m.Size, m.At)
	if failed(w, err) {
		return false
	}
	m.ID, err = res.LastInsertId()
	if failed(w, err) {
		return false
	}
	_, err = tx.Exec("INSERT INTO receipts(message_id,user_id) VALUES(?,?)", m.ID, m.To)
	if failed(w, err) || failed(w, tx.Commit()) {
		return false
	}
	ev := event{Type: "message", Message: &m}
	a.hub.emit(m.From, ev)
	a.hub.emit(m.To, ev)
	out(w, m)
	return true
}
func (a *app) read(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		IDs  []int64
		From int
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > 100 {
		reject(w, 400, "无效的已读请求")
		return
	}
	seen := time.Now().UnixMilli()
	args := []any{seen, u.ID, in.From}
	for _, id := range in.IDs {
		args = append(args, id)
	}
	_, err := a.db.Exec(`UPDATE receipts r JOIN messages m ON m.id=r.message_id SET r.seen=? WHERE r.user_id=? AND m.sender=? AND r.seen IS NULL AND r.message_id IN (`+strings.TrimSuffix(strings.Repeat("?,", len(in.IDs)), ",")+")", args...)
	if failed(w, err) {
		return
	}
	ev := event{Type: "seen", From: u.ID, To: in.From, IDs: in.IDs, Seen: seen}
	a.hub.emit(u.ID, ev)
	if in.From > 0 {
		a.hub.emit(in.From, ev)
	}
	out(w, seen)
}
func (a *app) upload(w http.ResponseWriter, r *http.Request, u user) {
	const limit = 10 << 20
	f, err := os.CreateTemp(filepath.Join(a.data, "images"), "upload-")
	if failed(w, err) {
		return
	}
	defer f.Close()
	keep := false
	defer func() {
		if !keep {
			os.Remove(f.Name())
		}
	}()
	n, err := io.Copy(f, http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		reject(w, 400, "图片最大 10 MiB")
		return
	}
	f.Seek(0, 0)
	c, kind, err := image.DecodeConfig(f)
	if err != nil || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 32000000 {
		reject(w, 400, "仅支持 3200 万像素以内的 PNG、JPEG、GIF")
		return
	}
	if failed(w, f.Close()) {
		return
	}
	keep = a.save(w, message{From: u.ID, To: pathID(r), Kind: "image", Body: filepath.Base(f.Name()) + "." + kind, Size: n})
}
func (a *app) image(w http.ResponseWriter, r *http.Request, u user) {
	var name string
	err := a.db.QueryRow(`SELECT m.body FROM messages m JOIN members b ON b.conversation_id=m.conversation_id WHERE b.user_id=? AND m.id=? AND m.kind='image'`, u.ID, pathID(r)).Scan(&name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/"+strings.TrimPrefix(filepath.Ext(name), "."))
	http.ServeFile(w, r, filepath.Join(a.data, "images", strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))))
}
