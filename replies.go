package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

type recipient struct {
	uid         int
	joinedAfter int64
}

// Only the server populates previews. An empty preview means the source is outside the viewer's history.
type replyPreview struct {
	Revision int    `json:"revision,omitempty"`
	ID       int64  `json:"id"`
	Author   string `json:"author,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Text     string `json:"text,omitempty"`
}

func summarize(id int64, author, kind, body string) *replyPreview {
	switch kind {
	case "recalled":
		return &replyPreview{ID: id, Kind: kind, Text: "原消息已撤回"}
	case "image":
		body = "[图片]"
	case "mixed":
		var parts []segment
		var text []string
		if json.Unmarshal([]byte(body), &parts) == nil {
			for _, p := range parts {
				if p.Image != "" {
					text = append(text, "[图片]")
				} else {
					text = append(text, p.Text)
				}
			}
		}
		body = strings.Join(text, " ")
	}
	words := []rune(strings.Join(strings.Fields(body), " "))
	if len(words) > 160 {
		words = append(words[:160], '…')
	}
	return &replyPreview{ID: id, Author: author, Kind: kind, Text: string(words)}
}

func (m *message) resolveReply(w http.ResponseWriter, tx *sql.Tx, cid int64) bool {
	if m.replyTo == 0 {
		return true
	}
	var revision int
	var name, kind, body string
	err := tx.QueryRow(`SELECT u.display_name,m.kind,m.body,m.revision FROM messages m
 JOIN users u ON u.id=m.sender
 JOIN members b ON b.conversation_id=m.conversation_id AND b.user_id=?
 WHERE m.id=? AND m.conversation_id=? AND m.id>b.joined_after FOR SHARE`, m.From, m.replyTo, cid).Scan(&name, &kind, &body, &revision)
	if err == sql.ErrNoRows {
		reject(w, 404, "无法引用该消息，请取消引用后重试")
		return false
	}
	if failed(w, err) {
		return false
	}
	m.Reply = summarize(m.replyTo, name, kind, body)
	m.Reply.Revision = revision
	return true
}

func (a *app) loadReplies(uid int, list []message) error {
	var args []any
	refs := map[int64]*message{}
	for i := range list {
		if list[i].replyTo == 0 {
			continue
		}
		list[i].Reply = &replyPreview{}
		refs[list[i].ID] = &list[i]
		args = append(args, list[i].ID)
	}
	if len(args) == 0 {
		return nil
	}
	// Both the reply and its source must belong to this viewer's current membership.
	rows, err := a.db.Query(`SELECT r.id,m.id,u.display_name,m.kind,m.body,m.revision FROM messages r
 JOIN messages m ON m.id=r.reply_to AND m.conversation_id=r.conversation_id
 JOIN users u ON u.id=m.sender
 JOIN members b ON b.conversation_id=m.conversation_id
 WHERE r.id IN (`+placeholders(len(args))+`) AND b.user_id=? AND m.id>b.joined_after`, append(args, uid)...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, source int64
		var revision int
		var name, kind, body string
		if err := rows.Scan(&id, &source, &name, &kind, &body, &revision); err != nil {
			return err
		}
		refs[id].Reply = summarize(source, name, kind, body)
		refs[id].Reply.Revision = revision
	}
	return rows.Err()
}

// Multipart messages carry only a numeric reference, never copied text or an author.
func uploadReply(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !r.URL.Query().Has("replyTo") {
		return 0, true
	}
	id, err := strconv.ParseInt(r.URL.Query().Get("replyTo"), 10, 64)
	if err != nil || id <= 0 {
		reject(w, 400, "引用编号无效")
		return 0, false
	}
	return id, true
}
