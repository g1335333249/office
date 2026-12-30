package main

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

var emojiChoices = strings.Fields("👍 ❤️ 😂 🎉 👏 🙏 ✅ 👀 🤝 💪 🌹 😍 😊 🤔 😮 😢 😅 😄 🤣 😎 🤗 🥳 😭 😡 👌 💯 🚀 🔥 ☕ 🎂 🌟 💡")

type reaction struct {
	User  int    `json:"user"`
	Name  string `json:"name"`
	Emoji string `json:"emoji"`
}
type reactionState struct {
	Version int64      `json:"reactionVersion,omitempty"`
	List    []reaction `json:"reactions,omitempty"`
}
type reactionUpdate struct {
	ID int64 `json:"id"`
	reactionState
}

type queryer interface {
	Query(string, ...any) (*sql.Rows, error)
}

// Read the entire page in one query. Include the version even after the last removal.
func fetchReactions(q queryer, states map[int64]*reactionState) error {
	if len(states) == 0 {
		return nil
	}
	args := make([]any, 0, len(states))
	for id := range states {
		args = append(args, id)
	}
	rows, err := q.Query(`SELECT m.id,m.reaction_version,r.emoji,r.user_id,u.display_name FROM messages m
 LEFT JOIN message_reactions r ON r.message_id=m.id LEFT JOIN users u ON u.id=r.user_id
 WHERE m.id IN (`+placeholders(len(args))+`) AND m.reaction_version>0 ORDER BY m.id,r.user_id,r.emoji`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, revision int64
		var emoji, name sql.NullString
		var user sql.NullInt64
		if err := rows.Scan(&id, &revision, &emoji, &user, &name); err != nil {
			return err
		}
		state := states[id]
		state.Version = revision
		if user.Valid {
			state.List = append(state.List, reaction{User: int(user.Int64), Name: name.String, Emoji: emoji.String})
		}
	}
	return rows.Err()
}
func (a *app) historyPage(w http.ResponseWriter, uid int, list []message) {
	if failed(w, a.loadReplies(uid, list)) {
		return
	}
	states := make(map[int64]*reactionState, len(list))
	for i := range list {
		states[list[i].ID] = &list[i].reactionState
	}
	if !failed(w, fetchReactions(a.db, states)) {
		out(w, list)
	}
}

func (a *app) react(w http.ResponseWriter, r *http.Request, u user) {
	var in struct {
		ID     int64
		Emoji  string
		Active bool
	}
	if !decode(w, r, &in) {
		return
	}
	if in.ID <= 0 || !slices.Contains(emojiChoices, in.Emoji) {
		reject(w, 400, "不支持此表情")
		return
	}
	tx, err := a.db.Begin()
	if failed(w, err) {
		return
	}
	defer tx.Rollback()
	// Serialize changes for this message, including reactions from other devices.
	var cid int64
	err = tx.QueryRow("SELECT conversation_id FROM messages WHERE id=? AND kind<>'recalled' FOR UPDATE", in.ID).Scan(&cid)
	if err == sql.ErrNoRows {
		http.NotFound(w, r)
		return
	}
	if failed(w, err) {
		return
	}
	rows, err := tx.Query("SELECT user_id FROM members WHERE conversation_id=? AND joined_after<? FOR SHARE", cid, in.ID)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	var audience []int
	for rows.Next() {
		var id int
		if failed(w, rows.Scan(&id)) {
			return
		}
		audience = append(audience, id)
	}
	if failed(w, rows.Err()) {
		return
	}
	if !slices.Contains(audience, u.ID) {
		http.NotFound(w, r)
		return
	}
	var result sql.Result
	if in.Active {
		var n int
		if failed(w, tx.QueryRow("SELECT COUNT(*) FROM message_reactions WHERE message_id=? AND user_id=? AND emoji<>?", in.ID, u.ID, in.Emoji).Scan(&n)) {
			return
		}
		if n >= 6 {
			reject(w, 400, "每条消息最多可回应 6 种表情")
			return
		}
		result, err = tx.Exec("INSERT INTO message_reactions(message_id,user_id,emoji) VALUES(?,?,?) ON DUPLICATE KEY UPDATE emoji=emoji", in.ID, u.ID, in.Emoji)
	} else {
		result, err = tx.Exec("DELETE FROM message_reactions WHERE message_id=? AND user_id=? AND emoji=?", in.ID, u.ID, in.Emoji)
	}
	if failed(w, err) {
		return
	}
	changed, err := result.RowsAffected()
	if failed(w, err) {
		return
	}
	if changed > 0 {
		_, err = tx.Exec("UPDATE messages SET reaction_version=reaction_version+1 WHERE id=?", in.ID)
		if failed(w, err) {
			return
		}
	}
	update := reactionUpdate{ID: in.ID}
	if failed(w, fetchReactions(tx, map[int64]*reactionState{in.ID: &update.reactionState})) || failed(w, tx.Commit()) {
		return
	}
	if changed > 0 {
		ev := event{Type: "reaction", Reaction: &update}
		for _, uid := range audience {
			a.hub.emit(uid, ev)
		}
	}
	out(w, update)
}
