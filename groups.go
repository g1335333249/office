package main

import (
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strings"
)

// Positive chat targets are user IDs. Negative ones refer to group conversations.
type groupMember struct {
	user
	Manager bool `json:"manager"`
}
type groupInfo struct {
	ID      int           `json:"id"`
	Name    string        `json:"name"`
	Owner   int           `json:"owner"`
	Members []groupMember `json:"members"`
}

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func (a *app) groupList(uid int) ([]person, error) {
	rows, err := a.db.Query(`SELECT -c.id,c.title,
 (SELECT COUNT(*) FROM members z WHERE z.conversation_id=c.id),
 (SELECT COUNT(*) FROM receipts r JOIN messages x ON x.id=r.message_id
  WHERE x.conversation_id=c.id AND x.kind<>'recalled' AND r.user_id=b.user_id AND r.seen IS NULL AND x.id>b.joined_after),
 COALESCE(CASE m.kind WHEN 'recalled' THEN '[消息已撤回]' WHEN 'mixed' THEN IF(m.size=0, LEFT(JSON_UNQUOTE(JSON_EXTRACT(m.body,'$[0].text')),60), '[图文]') WHEN 'image' THEN '[图片]' WHEN 'file' THEN CONCAT('[文件] ',m.body) ELSE LEFT(m.body,60) END,''),
 COALESCE(m.created,0)
 FROM members b JOIN conversations c ON c.id=b.conversation_id
 LEFT JOIN messages m ON m.id=(SELECT MAX(id) FROM messages WHERE conversation_id=c.id AND id>b.joined_after)
 WHERE b.user_id=? AND c.kind='group'`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var groups []person
	for rows.Next() {
		var p person
		p.Enabled = true
		if err = rows.Scan(&p.ID, &p.Name, &p.Count, &p.Unread, &p.Last, &p.At); err != nil {
			return nil, err
		}
		groups = append(groups, p)
	}
	return groups, rows.Err()
}

func (a *app) groupInfo(w http.ResponseWriter, r *http.Request, u user) {
	g := groupInfo{ID: pathID(r)}
	rows, err := a.db.Query(`SELECT c.title,c.owner_id,`+cols+`,b.is_manager
 FROM conversations c JOIN members self ON self.conversation_id=c.id AND self.user_id=?
 JOIN members b ON b.conversation_id=c.id JOIN users u ON u.id=b.user_id
 WHERE c.id=? AND c.kind='group' ORDER BY (c.owner_id=u.id) DESC,b.is_manager DESC,u.id`, u.ID, g.ID)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	online := a.hub.online()
	for rows.Next() {
		var p groupMember
		if failed(w, rows.Scan(&g.Name, &g.Owner, &p.ID, &p.Name, &p.Username, &p.Admin, &p.Enabled, &p.Department, &p.Listed, &p.Avatar, &p.Manager)) {
			return
		}
		p.Online = online[p.ID]
		g.Members = append(g.Members, p)
	}
	if failed(w, rows.Err()) {
		return
	}
	if len(g.Members) == 0 {
		reject(w, 403, "你已不在此群聊中")
		return
	}
	out(w, g)
}

type groupChange struct {
	ID           int
	Action, Name string
	Users        []int
	Target       int
}

func (a *app) groupChange(w http.ResponseWriter, r *http.Request, u user) {
	var in groupChange
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if (in.Action == "create" || in.Action == "rename") && (in.Name == "" || len([]rune(in.Name)) > 60) {
		reject(w, 400, "群名需为 1–60 个字")
		return
	}
	tx, err := a.db.Begin()
	if failed(w, err) {
		return
	}
	defer tx.Rollback()
	gid := in.ID
	owner := u.ID
	roles := map[int]bool{}
	if in.Action == "create" {
		res, e := tx.Exec("INSERT INTO conversations(kind,title,owner_id) VALUES('group',?,?)", in.Name, u.ID)
		if failed(w, e) {
			return
		}
		n, e := res.LastInsertId()
		if failed(w, e) {
			return
		}
		gid = int(n)
	} else {
		// Membership changes and message snapshots must be serialized per conversation.
		err = tx.QueryRow("SELECT owner_id FROM conversations WHERE id=? AND kind='group' FOR UPDATE", gid).Scan(&owner)
		if errors.Is(err, sql.ErrNoRows) {
			reject(w, 404, "群聊不存在")
			return
		}
		if failed(w, err) {
			return
		}
		rows, e := tx.Query("SELECT user_id,is_manager FROM members WHERE conversation_id=?", gid)
		if failed(w, e) {
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id int
			var manager bool
			if failed(w, rows.Scan(&id, &manager)) {
				return
			}
			roles[id] = manager
		}
		if failed(w, rows.Err()) {
			return
		}
		if _, ok := roles[u.ID]; !ok {
			reject(w, 403, "你不是该群成员")
			return
		}
	}
	isOwner := owner == u.ID
	isManager := isOwner || roles[u.ID]
	manager, member := roles[in.Target]
	deny := func() { reject(w, 403, "当前角色无权执行此操作") }
	switch in.Action {
	case "create", "invite":
		if !isManager {
			deny()
			return
		}
		ids := map[int]bool{}
		for _, id := range in.Users {
			if id <= 0 || id == u.ID {
				continue
			}
			if _, exists := roles[id]; !exists {
				ids[id] = true
			}
		}
		if len(ids) == 0 {
			reject(w, 400, "请至少选择一位新成员")
			return
		}
		if in.Action == "create" {
			ids[u.ID] = true
		}
		var last int64
		if failed(w, tx.QueryRow("SELECT COALESCE(MAX(id),0) FROM messages WHERE conversation_id=?", gid).Scan(&last)) {
			return
		}
		args := []any{gid, last}
		for id := range ids {
			args = append(args, id)
			roles[id] = false
		}
		res, e := tx.Exec("INSERT INTO members(conversation_id,user_id,joined_after) SELECT ?,id,? FROM users WHERE enabled AND id IN ("+placeholders(len(ids))+")", args...)
		if failed(w, e) {
			return
		}
		n, e := res.RowsAffected()
		if failed(w, e) {
			return
		}
		if int(n) != len(ids) {
			reject(w, 400, "存在不可用的账号，请重新选择")
			return
		}
	case "rename":
		if !isManager {
			deny()
			return
		}
		_, err = tx.Exec("UPDATE conversations SET title=? WHERE id=?", in.Name, gid)
	case "promote", "demote", "transfer":
		if !isOwner || !member || in.Target == owner {
			deny()
			return
		}
		if in.Action == "transfer" {
			var enabled bool
			if failed(w, tx.QueryRow("SELECT enabled FROM users WHERE id=? FOR UPDATE", in.Target).Scan(&enabled)) {
				return
			}
			if !enabled {
				reject(w, 400, "不能转让给已停用账号")
				return
			}
			_, err = tx.Exec("UPDATE conversations SET owner_id=? WHERE id=?", in.Target, gid)
			if failed(w, err) {
				return
			}
		}
		_, err = tx.Exec("UPDATE members SET is_manager=? WHERE conversation_id=? AND user_id=?", in.Action == "promote", gid, in.Target)
	case "remove", "leave":
		if in.Action == "leave" {
			if isOwner {
				reject(w, 400, "请先转让群主或解散群聊")
				return
			}
			in.Target = u.ID
		} else if !isManager || !member || in.Target == owner || in.Target == u.ID || manager && !isOwner {
			deny()
			return
		}
		_, err = tx.Exec("DELETE FROM members WHERE conversation_id=? AND user_id=?", gid, in.Target)
	case "dissolve":
		if !isOwner {
			deny()
			return
		}
		_, err = tx.Exec("DELETE FROM members WHERE conversation_id=?", gid)
		if failed(w, err) {
			return
		}
		_, err = tx.Exec("UPDATE conversations SET kind='closed',owner_id=NULL WHERE id=?", gid)
	default:
		reject(w, 400, "未知群管理操作")
		return
	}
	if failed(w, err) || failed(w, tx.Commit()) {
		return
	}
	// Includes both departing and newly joined users, without exposing a roster.
	for id := range roles {
		a.hub.emit(id, event{Type: "group", To: -gid})
	}
	out(w, gid)
}

type reader struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Seen     int64  `json:"seen"`
}

func (a *app) readers(w http.ResponseWriter, r *http.Request, u user) {
	rows, err := a.db.Query(`SELECT u.id,u.display_name,u.username,COALESCE(r.seen,0)
 FROM messages m JOIN conversations c ON c.id=m.conversation_id AND c.kind='group'
 JOIN members b ON b.conversation_id=c.id AND b.user_id=? AND m.id>b.joined_after
 JOIN receipts r ON r.message_id=m.id JOIN users u ON u.id=r.user_id
 WHERE m.id=? AND m.kind<>'recalled' ORDER BY r.seen DESC,u.id`, u.ID, pathID(r))
	if failed(w, err) {
		return
	}
	defer rows.Close()
	list := []reader{}
	for rows.Next() {
		var p reader
		if failed(w, rows.Scan(&p.ID, &p.Name, &p.Username, &p.Seen)) {
			return
		}
		list = append(list, p)
	}
	if failed(w, rows.Err()) {
		return
	}
	if len(list) == 0 {
		reject(w, 404, "消息不存在或不可见")
		return
	}
	out(w, list)
}

func (a *app) groupHistory(w http.ResponseWriter, u user, gid int, before int64) {
	rows, err := a.db.Query(`SELECT m.id,m.sender,u.display_name,m.kind,m.body,m.size,m.created,
 COALESCE(r.seen,0),(SELECT COUNT(*) FROM receipts WHERE message_id=m.id),
 (SELECT COUNT(seen) FROM receipts WHERE message_id=m.id),COALESCE(m.reply_to,0),m.revision,m.forwarded
 FROM members b JOIN conversations c ON c.id=b.conversation_id AND c.kind='group'
 JOIN messages m ON m.conversation_id=c.id AND m.id>b.joined_after
 JOIN users u ON u.id=m.sender LEFT JOIN receipts r ON r.message_id=m.id AND r.user_id=b.user_id
 WHERE c.id=? AND b.user_id=? AND m.id<? ORDER BY m.id DESC LIMIT 60`, gid, u.ID, before)
	if failed(w, err) {
		return
	}
	defer rows.Close()
	list := []message{}
	for rows.Next() {
		m := message{To: -gid}
		if failed(w, rows.Scan(&m.ID, &m.From, &m.Author, &m.Kind, &m.Body, &m.Size, &m.At, &m.Seen, &m.Total, &m.Read, &m.replyTo, &m.Revision, &m.Forwarded)) {
			return
		}
		list = append(list, m)
	}
	if !failed(w, rows.Err()) {
		a.historyPage(w, u.ID, list)
	}
}

func snapshot(w http.ResponseWriter, tx *sql.Tx, m *message) ([]recipient, bool) {
	gid := -m.To
	var id int
	err := tx.QueryRow("SELECT id FROM conversations WHERE id=? AND kind='group' FOR UPDATE", gid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		reject(w, 404, "群聊不存在")
		return nil, false
	}
	if failed(w, err) {
		return nil, false
	}
	rows, err := tx.Query(`SELECT u.id,u.display_name,b.joined_after FROM members b JOIN users u ON u.id=b.user_id WHERE b.conversation_id=? AND u.enabled ORDER BY u.id`, gid)
	if failed(w, err) {
		return nil, false
	}
	defer rows.Close()
	var dest []recipient
	for rows.Next() {
		var uid int
		var joined int64
		var name string
		if failed(w, rows.Scan(&uid, &name, &joined)) {
			return nil, false
		}
		if uid == m.From {
			m.Author = name
		} else {
			dest = append(dest, recipient{uid: uid, joinedAfter: joined})
		}
	}
	if failed(w, rows.Err()) {
		return nil, false
	}
	if m.Author == "" {
		reject(w, 403, "你不是该群的有效成员")
		return nil, false
	}
	if len(dest) == 0 {
		reject(w, 400, "请先邀请其他有效成员")
		return nil, false
	}
	m.Total = len(dest)
	return dest, true
}

func (a *app) attachGroups(w http.ResponseWriter, uid int, list []person) {
	groups, err := a.groupList(uid)
	if failed(w, err) {
		return
	}
	list = append(list, groups...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].At > list[j].At })
	out(w, list)
}
