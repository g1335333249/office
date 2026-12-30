package main

import (
	"encoding/json"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Store only server-generated image keys, in the same order as the draft.
// All parts share a message ID, a membership snapshot and a read receipt.
type segment struct {
	Doc   *richNode `json:"doc,omitempty"`
	Text  string    `json:"text,omitempty"`
	Image string    `json:"image,omitempty"`
}

func (a *app) mixed(w http.ResponseWriter, r *http.Request, u user) {
	replyTo, ok := uploadReply(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	reader, e := r.MultipartReader()
	if e != nil {
		reject(w, 400, "请使用图文格式")
		return
	}
	var parts []segment
	var paths []string
	var size int64
	keep := false
	defer func() {
		if !keep {
			for _, path := range paths {
				os.Remove(path)
			}
		}
	}()
	chars := 0
	rich := false
	for {
		part, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil || len(parts) >= 19 {
			reject(w, 400, "图文消息格式错误或超过 10 MiB")
			return
		}
		switch part.FormName() {
		case "rich":
			raw, err := io.ReadAll(io.LimitReader(part, 65536))
			var doc richNode
			if err != nil || len(raw) >= 65536 || !utf8.Valid(raw) || json.Unmarshal(raw, &doc) != nil {
				reject(w, 400, "格式过于复杂，请精简后发送")
				return
			}
			text, valid := richText(&doc)
			chars += utf8.RuneCountInString(text)
			if !valid || chars > 4000 {
				reject(w, 400, "请检查文字格式、链接和字数（最多 4000 字）")
				return
			}
			if strings.TrimSpace(text) != "" {
				parts = append(parts, segment{Text: text, Doc: &doc})
				rich = true
			}
		case "text":
			b, e := io.ReadAll(io.LimitReader(part, 16001))
			chars += utf8.RuneCount(b)
			if e != nil || chars > 4000 || !utf8.Valid(b) {
				reject(w, 400, "文字总长不能超过 4000 字")
				return
			}
			if len(b) > 0 {
				parts = append(parts, segment{Text: string(b)})
			}
		case "image":
			if len(paths) >= 9 {
				reject(w, 400, "一次最多发送 9 张图片")
				return
			}
			f, e := os.CreateTemp(filepath.Join(a.data, "images"), "upload-")
			if failed(w, e) {
				return
			}
			paths = append(paths, f.Name())
			n, e := io.Copy(f, part)
			size += n
			_, seekErr := f.Seek(0, 0)
			cfg, kind, imgErr := image.DecodeConfig(f)
			closeErr := f.Close()
			if failed(w, seekErr) || failed(w, closeErr) {
				return
			}
			if e != nil || imgErr != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Height)*int64(cfg.Width) > 32000000 {
				reject(w, 400, "图片无效或图文总大小超过 10 MiB")
				return
			}
			parts = append(parts, segment{Image: filepath.Base(f.Name()) + "." + kind})
		default:
			reject(w, 400, "未知图文内容")
			return
		}
	}
	if len(paths) == 0 && !rich {
		reject(w, 400, "请添加图片")
		return
	}
	raw, e := json.Marshal(parts)
	if failed(w, e) {
		return
	}
	if len(raw) > 65535 {
		reject(w, 400, "格式过于复杂，请精简后发送")
		return
	}
	m := message{replyTo: replyTo, From: u.ID, To: pathID(r), Kind: "mixed", Body: string(raw), Size: size}
	if len(parts) == 1 && parts[0].Image != "" {
		m.Kind = "image"
		m.Body = parts[0].Image
	}
	keep = a.save(w, m)
}
func imageKey(kind, body, index string) string {
	if kind == "image" {
		return body
	}
	var parts []segment
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || json.Unmarshal([]byte(body), &parts) != nil || i >= len(parts) {
		return ""
	}
	return strings.TrimSpace(parts[i].Image)
}
