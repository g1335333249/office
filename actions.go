package main

import (
	"database/sql"
	"net/http"
	"strconv"
)

type messageChange struct {
	ID       int64         `json:"id"`
	Revision int           `json:"revision"`
	Kind     string        `json:"kind"`
	Body     string        `json:"body"`
	Size     int64         `json:"size"`
	Preview  *replyPreview `json:"preview"`
}

func (a *app) recall(w http.ResponseWriter, r *http.Request, u user) {
	a.changeMessage(w, u.ID, int64(pathID(r)), -1, message{Kind: "recalled"})
}

// Only a revision published by this transaction can replace the displayed content.
// Existing receipts and the original message position survive edits.
func (a *app) changeMessage(w http.ResponseWriter, uid int, id int64, expected int, next message) bool {
	tx, err := a.db.Begin()
	if failed(w, err) {
		return false
	}
	defer tx.Rollback()
	var cid int64
	var revision int
	var kind, author string
	err = tx.QueryRow(`SELECT m.conversation_id,m.kind,m.revision,u.display_name FROM messages m
 JOIN members b ON b.conversation_id=m.conversation_id AND b.user_id=m.sender
 JOIN users u ON u.id=m.sender WHERE m.id=? AND m.sender=? AND m.id>b.joined_after FOR UPDATE`, id, uid).Scan(&cid, &kind, &revision, &author)
	if err == sql.ErrNoRows {
		reject(w, 404, "消息不存在或无权操作")
		return false
	}
	if failed(w, err) {
		return false
	}
	recall := next.Kind == "recalled"
	if kind == "recalled" {
		reject(w, 409, "原消息已撤回")
		return false
	}
	if !recall && (kind == "file" || expected != revision) {
		reject(w, 409, "消息已更新或不支持编辑，请重新打开")
		return false
	}
	rows, err := tx.Query("SELECT user_id FROM members WHERE conversation_id=? AND joined_after<? FOR SHARE", cid, id)
	if failed(w, err) {
		return false
	}
	defer rows.Close()
	var audience []int
	for rows.Next() {
		var user int
		if failed(w, rows.Scan(&user)) {
			return false
		}
		audience = append(audience, user)
	}
	if failed(w, rows.Err()) {
		return false
	}
	if recall {
		_, err = tx.Exec("DELETE FROM message_reactions WHERE message_id=?", id)
		if failed(w, err) {
			return false
		}
	}
	_, err = tx.Exec(`UPDATE messages SET kind=?,body=?,size=?,revision=revision+1,
 reply_to=IF(?,NULL,reply_to),forwarded=IF(?,FALSE,forwarded) WHERE id=?`, next.Kind, next.Body, next.Size, recall, recall, id)
	if failed(w, err) || failed(w, tx.Commit()) {
		return false
	}
	preview := summarize(id, author, next.Kind, next.Body)
	preview.Revision = revision + 1
	change := messageChange{ID: id, Kind: next.Kind, Body: next.Body, Size: next.Size, Revision: revision + 1, Preview: preview}
	ev := event{Type: "change", Change: &change}
	for _, user := range audience {
		a.hub.emit(user, ev)
	}
	out(w, change)
	return true
}

func (a *app) edit(w http.ResponseWriter, r *http.Request, u user) {
	var original message
	original.ID = int64(pathID(r))
	err := a.db.QueryRow(`SELECT m.kind,m.body,m.revision FROM messages m JOIN members b ON b.conversation_id=m.conversation_id
 AND b.user_id=m.sender WHERE m.id=? AND m.sender=? AND m.id>b.joined_after`, original.ID, u.ID).Scan(&original.Kind, &original.Body, &original.Revision)
	if err == sql.ErrNoRows {
		reject(w, 404, "消息不存在或无权操作")
		return
	}
	if failed(w, err) {
		return
	}
	revision, err := strconv.Atoi(r.URL.Query().Get("revision"))
	if err != nil || revision != original.Revision || original.Kind == "file" || original.Kind == "recalled" {
		reject(w, 409, "消息已更新或不支持编辑，请重新打开")
		return
	}
	a.readParts(w, r, u, &original)
}

type forwardRequest struct {
	ID       int64
	To       int
	Revision int
}

func (a *app) forward(w http.ResponseWriter, r *http.Request, u user) {
	var in forwardRequest
	if !decode(w, r, &in) {
		return
	}
	if in.ID <= 0 {
		reject(w, 400, "请选择要转发的消息")
		return
	}
	a.save(w, message{From: u.ID, To: in.To, source: &in})
}

// Copy just one visible message under a shared lock. No cross-chat reply, reactions,
// author details or download authorization are carried over to the new message.
func (m *message) copyForward(w http.ResponseWriter, tx *sql.Tx) bool {
	var revision int
	err := tx.QueryRow(`SELECT m.kind,m.body,m.size,m.revision FROM messages m
 JOIN members b ON b.conversation_id=m.conversation_id AND b.user_id=? WHERE m.id=? AND m.id>b.joined_after FOR SHARE`, m.From, m.source.ID).Scan(&m.Kind, &m.Body, &m.Size, &revision)
	if err == sql.ErrNoRows {
		reject(w, 404, "原消息不可见")
		return false
	}
	if failed(w, err) {
		return false
	}
	if m.Kind == "recalled" || revision != m.source.Revision {
		reject(w, 409, "原消息已撤回或更新，请重新选择")
		return false
	}
	m.Forwarded = true
	return true
}

// Used to revalidate a saved quote draft after reconnecting.
func (a *app) sourcePreview(w http.ResponseWriter, r *http.Request, u user) {
	var name, kind, body string
	var revision int
	id := int64(pathID(r))
	err := a.db.QueryRow(`SELECT u.display_name,m.kind,m.body,m.revision FROM messages m
 JOIN members b ON b.conversation_id=m.conversation_id AND b.user_id=?
 JOIN users u ON u.id=m.sender WHERE m.id=? AND m.id>b.joined_after`, u.ID, id).Scan(&name, &kind, &body, &revision)
	if err == sql.ErrNoRows {
		out(w, replyPreview{})
		return
	}
	if failed(w, err) {
		return
	}
	summary := summarize(id, name, kind, body)
	summary.Revision = revision
	out(w, summary)
}
