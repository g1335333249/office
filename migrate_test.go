package main

import "testing"

func TestPlan(t *testing.T) {
	a := migration{"0001_create.sql", "CREATE TABLE t(i INT);", "a"}
	b := migration{"0002_more.sql", "INSERT INTO t VALUES(1);", "b"}
	files := []migration{b, a}
	for i, prior := range [][]migration{nil, {a}, {a, b}} {
		todo, err := plan(files, prior)
		if err != nil || len(todo) != 2-i || i == 1 && todo[0] != b {
			t.Fatal(todo, err)
		}
	}
	for _, pair := range []struct{ files, prior []migration }{
		{[]migration{b}, []migration{a}}, {[]migration{a}, []migration{a, b}},
		{[]migration{a, a}, nil}, {[]migration{{name: "bad.sql"}}, nil},
		{files, []migration{{name: a.name, checksum: "edited"}}},
	} {
		if _, err := plan(pair.files, pair.prior); err == nil {
			t.Fatal("accepted invalid history")
		}
	}
}
