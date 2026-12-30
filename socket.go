package main

import (
	"bytes"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type event struct {
	Change   *messageChange  `json:"change,omitempty"`
	Reaction *reactionUpdate `json:"reaction,omitempty"`
	Counts   map[int64]int   `json:"counts,omitempty"`
	Type     string          `json:"type"`
	Message  *message        `json:"message,omitempty"`
	IDs      []int64         `json:"ids,omitempty"`
	Seen     int64           `json:"seen,omitempty"`
	From     int             `json:"from,omitempty"`
	To       int             `json:"to,omitempty"`
	File     int64           `json:"file,omitempty"`
	SDP      string          `json:"sdp,omitempty"`
	Source   string          `json:"source,omitempty"`
	Dest     string          `json:"dest,omitempty"`
	Transfer string          `json:"transfer,omitempty"`
}
type client struct {
	version string
	uid     int
	sid     string
	token   []byte
	conn    *websocket.Conn
	queue   chan event
	done    chan struct{}
}
type hub struct {
	sync.RWMutex
	clients map[*client]bool
}

func (h *hub) online() map[int]bool {
	h.RLock()
	defer h.RUnlock()
	o := map[int]bool{}
	for c := range h.clients {
		o[c.uid] = true
	}
	return o
}
func (h *hub) drop(uid int, token []byte) {
	h.RLock()
	defer h.RUnlock()
	for c := range h.clients {
		if c.uid == uid && (token == nil || bytes.Equal(c.token, token)) {
			c.conn.Close()
		}
	}
}
func (h *hub) emit(uid int, ev event) {
	h.RLock()
	defer h.RUnlock()
	for c := range h.clients {
		if (uid == 0 || uid == c.uid) && (ev.Dest == "" || ev.Dest == c.sid) {
			select {
			case c.queue <- ev:
			default:
				c.conn.Close()
			}
		}
	}
}
func (a *app) socket(w http.ResponseWriter, r *http.Request, u user) {
	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == a.origin }}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &client{version: clientVersion(r), uid: u.ID, sid: random(), token: token(r), conn: ws, queue: make(chan event, 128), done: make(chan struct{})}
	h := &a.hub
	h.Lock()
	if a.updates.current.Load().blocks(c.version) {
		h.Unlock()
		ws.Close()
		return
	}
	if h.clients == nil {
		h.clients = map[*client]bool{}
	}
	h.clients[c] = true
	h.Unlock()
	defer func() {
		h.Lock()
		delete(h.clients, c)
		h.Unlock()
		close(c.done)
		ws.Close()
		h.emit(0, event{Type: "sync"})
	}()
	h.emit(0, event{Type: "sync"})
	go func() {
		defer ws.Close()
		tick := time.NewTicker(25 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-c.done:
				return
			case ev := <-c.queue:
				ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if ws.WriteJSON(ev) != nil {
					return
				}
			case <-tick.C:
				if _, err := a.current(r); err != nil {
					return
				}
				if ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)) != nil {
					return
				}
			}
		}
	}()
	ws.SetReadLimit(32768)
	ws.SetReadDeadline(time.Now().Add(time.Minute))
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(time.Minute)) })
	for {
		var in event
		if ws.ReadJSON(&in) != nil {
			return
		}
		if in.Type != "offer" && in.Type != "answer" || in.File <= 0 || len(in.Transfer) > 64 || len(in.Dest) > 64 {
			continue
		}
		// Resolve the recipient from the authenticated socket or the answer's destination.
		receiver := u.ID
		if in.Type == "answer" {
			receiver = 0
			h.RLock()
			for dst := range h.clients {
				if dst.sid == in.Dest {
					receiver = dst.uid
					break
				}
			}
			h.RUnlock()
			if receiver == 0 {
				continue
			}
		} else {
			in.Dest = ""
		}
		var sender int
		if a.db.QueryRow(`SELECT m.sender FROM messages m
 JOIN receipts r ON m.id=r.message_id AND r.user_id=?
 JOIN members b ON b.conversation_id=m.conversation_id AND b.user_id=r.user_id
 JOIN members s ON s.conversation_id=m.conversation_id AND s.user_id=m.sender
 WHERE m.id=? AND m.kind='file' AND m.id>b.joined_after AND m.id>s.joined_after`, receiver, in.File).Scan(&sender) != nil {
			continue
		}
		target := sender
		if in.Type == "answer" {
			if u.ID != sender {
				continue
			}
			target = receiver
		}
		h.emit(target, event{Type: in.Type, File: in.File, From: u.ID, Source: c.sid, Dest: in.Dest, Transfer: in.Transfer, SDP: in.SDP})
	}
}
