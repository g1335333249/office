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
	Count int `json:"count,omitempty"`
	user
	Unread int    `json:"unread"`
	Last   string `json:"last"`
	At     int64  `json:"at"`
}
type message struct {
	source    *forwardRequest
	Revision  int  `json:"revision"`
	Forwarded bool `json:"forwarded,omitempty"`
	replyTo   int64
	Reply     *replyPreview `json:"reply,omitempty"`
	reactionState
	Author string `json:"author,omitempty"`
	Total  int    `json:"total"`
	Read   int    `json:"read"`
	ID     int64  `json:"id"`
	From   int    `json:"from"`
	To     int    `json:"to"`
	Kind   string `json:"kind"`
	Body   string `json:"body"`
	Size   int64  `json:"size"`
	At     int64  `json:"at"`
	Seen   int64  `json:"seen"`
}

func dm(i, j int) string { return fmt.Sprintf("%d:%d", min(i, j), max(i, j)) }
func (a *app) people(w http.ResponseWriter, r *http.Request, u user) {
	rows, err := a.db.Query(`SELECT `+cols+`,
 (SELECT COUNT(*) FROM receipts r JOIN messages x ON r.message_id=x.id WHERE x.conversation_id=c.id AND x.kind<>'recalled' AND r.user_id=? AND r.seen IS NULL),
 COALESCE(CASE m.kind WHEN 'recalled' THEN '[消息已撤回]' WHEN 'mixed' THEN IF(m.size=0, LEFT(JSON_UNQUOTE(JSON_EXTRACT(m.body,'$[0].text')),60), '[图文]') WHEN 'image' THEN '[图片]' WHEN 'file' THEN CONCAT('[文件] ',m.body) ELSE LEFT(m.body,60) END,''),
 COALESCE(m.created,0)
 FROM users u LEFT JOIN conversations c ON c.dm_key=CONCAT(LEAST(?,u.id),':',GREATEST(?,u.id))
 LEFT JOIN messages m ON m.id=(SELECT MAX(id) FROM messages WHERE conversation_id=c.id)
 WHERE u.id<>? AND (NOT u.is_admin OR u.listed OR c.id IS NOT NULL) AND (u.enabled OR c.id IS NOT NULL) ORDER BY m.created DESC,u.id`, u.ID, u.ID, u.ID, u.ID)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	list := []person{}
	online := a.hub.online()
	for rows.Next() {
		var p person
		if failed(w, rows.Scan(&p.ID, &p.Name, &p.Username, &p.Admin, &p.Enabled, &p.Department, &p.Listed, &p.Avatar, &p.Unread, &p.Last, &p.At)) {
			return
		}
		p.Online = online[p.ID]
		list = append(list, p)
	}
	if !failed(w, rows.Err()) {
		a.attachGroups(w, u.ID, list)
	}
}
func pathID(r *http.Request) int { id, _ := strconv.Atoi(r.PathValue("id")); return id }
func (a *app) history(w http.ResponseWriter, r *http.Request, u user) {
	id := pathID(r)
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	if before <= 0 {
		before = 1<<63 - 1
	}
	if id < 0 {
		a.groupHistory(w, u, -id, before)
		return
	}
	rows, err := a.db.Query(`SELECT m.id,m.sender,r.user_id,m.kind,m.body,m.size,m.created,COALESCE(r.seen,0),COALESCE(m.reply_to,0),m.revision,m.forwarded
 FROM conversations c JOIN messages m ON m.conversation_id=c.id JOIN receipts r ON r.message_id=m.id
 WHERE c.dm_key=? AND m.id<? ORDER BY m.id DESC LIMIT 60`, dm(id, u.ID), before)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	ms := []message{}
	for rows.Next() {
		var m message
		if failed(w, rows.Scan(&m.ID, &m.From, &m.To, &m.Kind, &m.Body, &m.Size, &m.At, &m.Seen, &m.replyTo, &m.Revision, &m.Forwarded)) {
			return
		}
		ms = append(ms, m)
	}
	if !failed(w, rows.Err()) {
		a.historyPage(w, u.ID, ms)
	}
}
func (a *app) send(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		To            int
		Kind, Body    string
		Size, ReplyTo int64
	}
	if !decode(w, r, &in) {
		return
	}
	m := message{replyTo: in.ReplyTo, From: u.ID, To: in.To, Kind: in.Kind, Body: strings.TrimSpace(in.Body)}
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
	if m.To == 0 || m.To == m.From {
		reject(w, 400, "收件人无效")
		return false
	}
	tx, err := a.db.Begin()
	if failed(w, err) {
		return false
	}
	defer tx.Rollback()
	var cid int64
	var dest []recipient
	if m.To < 0 {
		var ok bool
		dest, ok = snapshot(w, tx, &m)
		if !ok {
			return false
		}
		cid = -int64(m.To)
	} else {
		dest = []recipient{{uid: m.To}}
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
		cid, err = res.LastInsertId()
		if failed(w, err) {
			return false
		}
		_, err = tx.Exec("INSERT INTO members(conversation_id,user_id) VALUES(?,?),(?,?) ON DUPLICATE KEY UPDATE user_id=user_id", cid, min(m.From, m.To), cid, max(m.From, m.To))
		if failed(w, err) {
			return false
		}
	}
	if m.source != nil && !m.copyForward(w, tx) {
		return false
	}
	if !m.resolveReply(w, tx, cid) {
		return false
	}
	m.At = time.Now().UnixMilli()
	res, err := tx.Exec("INSERT INTO messages(conversation_id,sender,kind,body,size,created,reply_to,forwarded) VALUES(?,?,?,?,?,?,NULLIF(?,0),?)", cid, m.From, m.Kind, m.Body, m.Size, m.At, m.replyTo, m.Forwarded)
	if failed(w, err) {
		return false
	}
	m.ID, err = res.LastInsertId()
	if failed(w, err) {
		return false
	}
	args := make([]any, 0, len(dest)*2)
	for _, recipient := range dest {
		args = append(args, m.ID, recipient.uid)
	}
	_, err = tx.Exec("INSERT INTO receipts(message_id,user_id) VALUES "+strings.TrimSuffix(strings.Repeat("(?,?),", len(dest)), ","), args...)
	if failed(w, err) || failed(w, tx.Commit()) {
		return false
	}
	ev := event{Type: "message", Message: &m}
	a.hub.emit(m.From, ev)
	hidden := m
	hidden.Reply = &replyPreview{}
	for _, recipient := range dest {
		if m.Reply != nil && m.replyTo <= recipient.joinedAfter {
			a.hub.emit(recipient.uid, event{Type: "message", Message: &hidden})
		} else {
			a.hub.emit(recipient.uid, ev)
		}
	}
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
	tx, err := a.db.Begin()
	if failed(w, err) {
		return
	}
	defer tx.Rollback()
	args := []any{u.ID}
	for _, id := range in.IDs {
		args = append(args, id)
	}
	clause := "c.kind='dm' AND m.sender=?"
	if in.From < 0 {
		clause = "c.kind='group' AND c.id=?"
		args = append(args, -in.From)
	} else {
		args = append(args, in.From)
	}
	rows, err := tx.Query(`SELECT r.message_id,m.sender FROM receipts r JOIN messages m ON m.id=r.message_id
 JOIN conversations c ON c.id=m.conversation_id JOIN members b ON b.conversation_id=c.id AND b.user_id=r.user_id
 WHERE r.user_id=? AND r.seen IS NULL AND m.kind<>'recalled' AND m.id>b.joined_after AND r.message_id IN (`+placeholders(len(in.IDs))+") AND "+clause+" ORDER BY r.message_id FOR UPDATE", args...)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	ids := []int64{}
	bySender := map[int][]int64{}
	for rows.Next() {
		var id int64
		var sender int
		if failed(w, rows.Scan(&id, &sender)) {
			return
		}
		ids = append(ids, id)
		bySender[sender] = append(bySender[sender], id)
	}
	if failed(w, rows.Err()) {
		return
	}
	seen := time.Now().UnixMilli()
	if len(ids) == 0 {
		out(w, seen)
		return
	}
	args = []any{seen, u.ID}
	for _, id := range ids {
		args = append(args, id)
	}
	_, err = tx.Exec("UPDATE receipts SET seen=? WHERE user_id=? AND message_id IN ("+placeholders(len(ids))+")", args...)
	if failed(w, err) || failed(w, tx.Commit()) {
		return
	}
	ev := event{Type: "seen", From: u.ID, To: in.From, IDs: ids, Seen: seen}
	a.hub.emit(u.ID, ev)
	if in.From < 0 {
		counts, e := a.db.Query("SELECT message_id,COUNT(seen) FROM receipts WHERE message_id IN ("+placeholders(len(ids))+") GROUP BY message_id", args[2:]...)
		if failed(w, e) {
			return
		}
		defer counts.Close()
		ev.Counts = map[int64]int{}
		for counts.Next() {
			var id int64
			var n int
			if failed(w, counts.Scan(&id, &n)) {
				return
			}
			ev.Counts[id] = n
		}
		if failed(w, counts.Err()) {
			return
		}
	}
	for uid, subset := range bySender {
		ev.IDs = subset
		a.hub.emit(uid, ev)
	}
	out(w, seen)
}
func (a *app) upload(w http.ResponseWriter, r *http.Request, u user) {
	replyTo, ok := uploadReply(w, r)
	if !ok {
		return
	}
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
	keep = a.save(w, message{replyTo: replyTo, From: u.ID, To: pathID(r), Kind: "image", Body: filepath.Base(f.Name()) + "." + kind, Size: n})
}
func (a *app) image(w http.ResponseWriter, r *http.Request, u user) {
	var name, kind string
	err := a.db.QueryRow(`SELECT m.kind,m.body FROM messages m JOIN members b ON b.conversation_id=m.conversation_id WHERE b.user_id=? AND m.id>b.joined_after AND m.id=? AND m.kind IN ('image','mixed')`, u.ID, pathID(r)).Scan(&kind, &name)
	name = imageKey(kind, name, r.URL.Query().Get("part"))
	if err != nil || name == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/"+strings.TrimPrefix(filepath.Ext(name), "."))
	http.ServeFile(w, r, filepath.Join(a.data, "images", strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))))
}
