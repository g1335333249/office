package main

import "testing"

func TestWindowsVersionPolicy(t *testing.T) {
	p := release{Version: "0.4.10", Force: true}
	for _, v := range []string{"0.4.9", "0.3.90", "1.0", "0.4.0002", "invalid"} {
		if !p.blocks(v) {
			t.Error("allowed", v)
		}
	}
	for _, v := range []string{"", "0.4.10", "0.4.11", "0.5.0", "1.0.0"} {
		if p.blocks(v) {
			t.Error("blocked", v)
		}
	}
	p.Force = false
	if p.blocks("0.3.0") {
		t.Error("optional update blocked login")
	}
}
func TestInstallerURL(t *testing.T) {
	for _, s := range []string{"file:///setup.exe", "http://user:pass@host/a.exe", "javascript:bad", "https://host/other.zip", "//host/a.exe", "https://host/file.exe#x"} {
		if validInstaller(s) {
			t.Error(s)
		}
	}
	if !validInstaller("https://updates.example.lan/app/setup.exe") {
		t.Fatal("valid link rejected")
	}
}
