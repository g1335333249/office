package main

import (
	"net/url"
	"strings"
)

// Keep a small subset of the editor schema. Images always travel as separate upload parts.
type richAttrs struct {
	Href  string `json:"href,omitempty"`
	Start int    `json:"start,omitempty"`
}
type richMark struct {
	Type  string     `json:"type"`
	Attrs *richAttrs `json:"attrs,omitempty"`
}
type richNode struct {
	Type    string     `json:"type"`
	Text    string     `json:"text,omitempty"`
	Attrs   *richAttrs `json:"attrs,omitempty"`
	Marks   []richMark `json:"marks,omitempty"`
	Content []richNode `json:"content,omitempty"`
}

func validLink(s string) bool {
	u, err := url.Parse(s)
	return err == nil && len(s) <= 2048 && !strings.ContainsAny(s, "\\\r\n\t") && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.Hostname() != ""
}

// Build a plain text fallback for previews, copy and clients predating the toolbar.
func richText(doc *richNode) (string, bool) {
	if doc == nil || doc.Type != "doc" {
		return "", false
	}
	var plain strings.Builder
	var visit func(*richNode, string, int) bool
	visit = func(n *richNode, parent string, depth int) bool {
		if depth > 12 {
			return false
		}
		block := parent == "doc" || parent == "blockquote" || parent == "listItem"
		inline := parent == "paragraph"
		if n.Type != "text" && (len(n.Marks) != 0 || n.Text != "") {
			return false
		}
		if n.Type != "orderedList" {
			n.Attrs = nil
		}
		switch n.Type {
		case "doc":
			if depth != 0 || len(n.Content) == 0 {
				return false
			}
		case "blockquote", "orderedList", "bulletList":
			if !block || len(n.Content) == 0 {
				return false
			}
			if n.Attrs != nil && (n.Attrs.Start < 1 || n.Attrs.Start > 999999 || n.Attrs.Href != "") {
				return false
			}
		case "listItem":
			if (parent != "orderedList" && parent != "bulletList") || len(n.Content) == 0 || n.Content[0].Type != "paragraph" {
				return false
			}
		case "paragraph", "codeBlock":
			if !block {
				return false
			}
		case "hardBreak":
			if !inline || len(n.Content) > 0 {
				return false
			}
			plain.WriteByte('\n')
		case "text":
			if (!inline && parent != "codeBlock") || n.Text == "" || len(n.Content) > 0 || len(n.Marks) > 6 {
				return false
			}
			seen := map[string]bool{}
			for i := range n.Marks {
				m := &n.Marks[i]
				if seen[m.Type] {
					return false
				}
				seen[m.Type] = true
				switch m.Type {
				case "bold", "strike", "italic", "underline", "code":
					m.Attrs = nil
				case "link":
					if m.Attrs == nil || !validLink(m.Attrs.Href) {
						return false
					}
					m.Attrs.Start = 0
				default:
					return false
				}
			}
			plain.WriteString(n.Text)
		default:
			return false
		}
		for i := range n.Content {
			if i > 0 && n.Type != "paragraph" && n.Type != "codeBlock" {
				plain.WriteByte('\n')
			}
			if !visit(&n.Content[i], n.Type, depth+1) {
				return false
			}
		}
		return true
	}
	ok := visit(doc, "", 0)
	return plain.String(), ok
}
