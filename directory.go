package main

import (
	"bytes"
	"database/sql"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"strings"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

type department struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Parent int    `json:"parent"`
}

func (a *app) departments(w http.ResponseWriter, r *http.Request, u user) {
	rows, e := a.db.Query("SELECT id,name,COALESCE(parent_id,0) FROM departments ORDER BY name,id")
	if failed(w, e) {
		return
	}
	defer rows.Close()
	list := []department{}
	for rows.Next() {
		var d department
		if failed(w, rows.Scan(&d.ID, &d.Name, &d.Parent)) {
			return
		}
		list = append(list, d)
	}
	if !failed(w, rows.Err()) {
		out(w, list)
	}
}
func badDirectory(w http.ResponseWriter, err error) bool {
	var e *mysql.MySQLError
	if errors.As(err, &e) {
		switch e.Number {
		case 1062:
			reject(w, 409, "同级部门名或登录账号已存在")
			return true
		case 1451:
			reject(w, 409, "部门下还有成员或子部门，请先移出")
			return true
		case 1452:
			reject(w, 400, "部门不存在")
			return true
		}
	}
	return failed(w, err)
}
func (a *app) editDepartment(w http.ResponseWriter, r *http.Request, u user) {
	var d struct {
		department
		Delete bool
	}
	if !decode(w, r, &d) {
		return
	}
	d.Name = strings.TrimSpace(d.Name)
	if !d.Delete && (d.Name == "" || len([]rune(d.Name)) > 60) {
		reject(w, 400, "部门名称需为 1–60 字")
		return
	}
	tx, e := a.db.Begin()
	if failed(w, e) {
		return
	}
	defer tx.Rollback()
	rows, e := tx.Query("SELECT id,COALESCE(parent_id,0) FROM departments ORDER BY id FOR UPDATE")
	if failed(w, e) {
		return
	}
	defer rows.Close()
	tree := map[int]int{}
	for rows.Next() {
		var id, parent int
		if failed(w, rows.Scan(&id, &parent)) {
			return
		}
		tree[id] = parent
	}
	if failed(w, rows.Err()) {
		return
	}
	if _, ok := tree[d.ID]; !ok && (d.ID != 0 || d.Delete) {
		reject(w, 404, "部门不存在")
		return
	}
	if d.Delete {
		_, e = tx.Exec("DELETE FROM departments WHERE id=?", d.ID)
	} else {
		for x := d.Parent; x != 0; x = tree[x] {
			if x == d.ID {
				reject(w, 400, "上级不能是本部门或其子部门")
				return
			}
		}
		if d.ID == 0 {
			var res sql.Result
			res, e = tx.Exec("INSERT INTO departments(name,parent_id) VALUES(?,NULLIF(?,0))", d.Name, d.Parent)
			if e == nil {
				n, _ := res.LastInsertId()
				d.ID = int(n)
			}
		} else {
			_, e = tx.Exec("UPDATE departments SET name=?,parent_id=NULLIF(?,0) WHERE id=?", d.Name, d.Parent, d.ID)
		}
	}
	if badDirectory(w, e) || failed(w, tx.Commit()) {
		return
	}
	a.hub.emit(0, event{Type: "directory"})
	out(w, d.ID)
}
func (a *app) editUser(w http.ResponseWriter, r *http.Request, u user) {
	var c struct {
		ID                       int
		Username, Name, Password string
		Department               int
		Listed                   bool
	}
	if !decode(w, r, &c) {
		return
	}
	c.Name = strings.TrimSpace(c.Name)
	if !valid.MatchString(c.Username) || c.Name == "" || len([]rune(c.Name)) > 60 {
		reject(w, 400, "账号或姓名格式错误")
		return
	}
	tx, e := a.db.Begin()
	if failed(w, e) {
		return
	}
	defer tx.Rollback()
	var isAdmin bool
	e = tx.QueryRow("SELECT is_admin FROM users WHERE id=? FOR UPDATE", c.ID).Scan(&isAdmin)
	if errors.Is(e, sql.ErrNoRows) {
		reject(w, 404, "账号不存在")
		return
	}
	if failed(w, e) {
		return
	}
	_, e = tx.Exec("UPDATE users SET username=?,display_name=?,department_id=NULLIF(?,0),listed=? WHERE id=?", c.Username, c.Name, c.Department, isAdmin && c.Listed, c.ID)
	if badDirectory(w, e) {
		return
	}
	if c.Password != "" {
		if len(c.Password) < 10 || len(c.Password) > 72 {
			reject(w, 400, "密码需为 10–72 字节")
			return
		}
		hash, e := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
		if failed(w, e) {
			return
		}
		_, e = tx.Exec("UPDATE users SET password_hash=? WHERE id=?", hash, c.ID)
		if failed(w, e) {
			return
		}
		_, e = tx.Exec("DELETE FROM sessions WHERE user_id=?", c.ID)
		if failed(w, e) {
			return
		}
	}
	if failed(w, tx.Commit()) {
		return
	}
	if c.Password != "" {
		a.hub.drop(c.ID, nil)
	}
	a.hub.emit(0, event{Type: "directory"})
	out(w, true)
}
func (a *app) avatar(w http.ResponseWriter, r *http.Request, u user) {
	id := pathID(r)
	if r.Method == "GET" || r.Method == "HEAD" {
		var raw []byte
		if e := a.db.QueryRow("SELECT avatar FROM users WHERE id=?", id).Scan(&raw); e != nil || len(raw) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, no-cache")
		w.Write(raw)
		return
	}
	if id != u.ID && !u.Admin {
		reject(w, 403, "只能修改本人头像")
		return
	}
	var data []byte
	if r.URL.Query().Get("reset") != "1" {
		raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if e != nil || err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 512 || cfg.Height > 512 {
			reject(w, 400, "头像需为 512 像素以内的有效图片")
			return
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			reject(w, 400, "无效的头像")
			return
		}
		var buf bytes.Buffer
		if failed(w, png.Encode(&buf, img)) {
			return
		}
		data = buf.Bytes()
	}
	res, err := a.db.Exec("UPDATE users SET avatar=?,avatar_version=IF(?,0,avatar_version+1) WHERE id=?", data, len(data) == 0, id)
	if failed(w, err) {
		return
	}
	if n, _ := res.RowsAffected(); n == 0 && data != nil {
		reject(w, 404, "账号不存在")
		return
	}
	a.hub.emit(0, event{Type: "directory"})
	out(w, true)
}
