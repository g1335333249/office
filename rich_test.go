package main

import (
	"encoding/json"
	"testing"
)

func TestRichMessages(t *testing.T) {
	var doc richNode
	if err := json.Unmarshal([]byte(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"研发","marks":[{"type":"bold"}]},{"type":"hardBreak"},{"type":"text","text":"蓝信","marks":[{"type":"link","attrs":{"href":"https://chat.lan/"}}]}]}]}`), &doc); err != nil {
		t.Fatal(err)
	}
	if plain, ok := richText(&doc); !ok || plain != "研发\n蓝信" {
		t.Fatal(plain)
	}
	for _, link := range []string{"javascript:alert(1)", "data:text/html,hi", "file:///x", "http://user@host/", "//host/x", "http://"} {
		doc.Content[0].Content[2].Marks[0].Attrs.Href = link
		if _, ok := richText(&doc); ok {
			t.Fatal(link)
		}
	}
	for _, kind := range []string{"image", "upload", "script", "text", "listItem", "doc"} {
		if _, ok := richText(&richNode{Type: "doc", Content: []richNode{{Type: kind}}}); ok {
			t.Fatal(kind)
		}
	}
}
