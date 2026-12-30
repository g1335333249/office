package main

import (
	"strings"
	"testing"
)

func TestReplySummary(t *testing.T) {
	for _, tt := range []struct{ kind, body, want string }{
		{"mixed", `[{"text":"周会"},{"image":"private.png"},{"text":"记录"}]`, "周会 [图片] 记录"},
		{"image", "private.png", "[图片]"},
		{"file", "报告.pdf", "报告.pdf"},
		{"text", "\n  研讨会  \n  下午两点", "研讨会 下午两点"},
		{"text", strings.Repeat("蓝", 161), strings.Repeat("蓝", 160) + "…"},
	} {
		r := summarize(42, "小李", tt.kind, tt.body)
		if r.Text != tt.want || r.ID != 42 || r.Author != "小李" {
			t.Fatal(r)
		}
	}
}
