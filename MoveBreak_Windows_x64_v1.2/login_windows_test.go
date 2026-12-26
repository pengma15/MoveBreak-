//go:build windows && amd64

package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// These integration tests never touch the actual Windows Startup directory.
// The shortcut points to inert text files and is never opened or executed.
func TestLoginLinkInDisposableDirectory(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := loginOLE.NewProc("CoInitializeEx").Call(0, 2)
	if err := loginHRESULT("CoInitializeEx", hr); err != nil {
		t.Fatal(err)
	}
	defer loginOLE.NewProc("CoUninitialize").Call()

	base := t.TempDir()
	folder := filepath.Join(base, "模拟 启动目录")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "原始 位置.txt")
	moved := filepath.Join(base, "更新 位置.txt")
	for _, name := range []string{target, moved} {
		if err := os.WriteFile(name, []byte("test only"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	on, off := true, false
	check := func(command *bool, want bool) {
		t.Helper()
		got, err := loginAt(folder, target, command)
		if got != want || err != nil {
			t.Fatalf("login state = %v, %v, want %v", got, err, want)
		}
	}
	check(nil, false)
	check(&on, true)
	check(nil, true)
	check(&on, true)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	target = moved
	check(nil, false) // stale path, no implicit repair
	check(&on, true)
	check(nil, true)
	check(&off, false)
	check(&off, false)
	check(nil, false)
	if files, err := os.ReadDir(folder); err != nil || len(files) != 0 {
		t.Fatalf("temporary files remained: %v, %v", files, err)
	}

	path := filepath.Join(folder, loginShortcut)
	const foreign = "Unrelated file"
	if err := os.WriteFile(path, []byte(foreign), 0600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []*bool{nil, &on, &off} {
		if _, err := loginAt(folder, target, command); err == nil {
			t.Fatal("unrecognized file was accepted")
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != foreign {
			t.Fatal("unrelated file changed")
		}
	}
}
