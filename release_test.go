package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"debug/pe"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Set only by the release build, after compiling both files. Never point a
// host at a developer's save or print a child process's private console.
func TestPackagedHost(t *testing.T) {
	dir := os.Getenv("WGJX_RELEASE_DIR")
	if dir == "" {
		t.Skip("run by scripts/build.sh")
	}
	exe, err := os.ReadFile(filepath.Join(dir, "wgjx.exe"))
	if err != nil {
		t.Fatal(err)
	}
	testWindowsKit(t, dir, exe)
	win, err := pe.NewFile(bytes.NewReader(exe))
	if err != nil {
		t.Fatal(err)
	}
	defer win.Close()
	h, ok := win.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || win.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_CUI {
		t.Fatal("expected a Windows x64 console host")
	}
	index, err := assets.ReadFile("web/dist/index.html")
	if err != nil || len(index) == 0 || !bytes.Contains(exe, index) {
		t.Fatal("Windows build does not include the current entry page")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return
	}
	program, err := os.ReadFile(filepath.Join(dir, "wgjx-linux-amd64"))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "办公室 #1")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "wgjx")
	if err := os.WriteFile(binary, program, 0700); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	command := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = other
		return cmd
	}
	runCheck := func(expect string, args ...string) {
		t.Helper()
		out, err := command(args...).CombinedOutput()
		if err != nil || !bytes.Contains(out, []byte(expect)) {
			t.Fatalf("failed to verify %s (%v)", args[0], err)
		}
	}
	const addr = "127.0.0.1:0"
	runCheck("linux/amd64", "-version")
	runCheck("自检通过", "-doctor", "-addr", addr)
	data := filepath.Join(root, "data", "world.db")
	if _, err := os.Stat(filepath.Dir(data)); !os.IsNotExist(err) {
		t.Fatal("check created a live data directory")
	}
	startStop := func(expected string, args ...string) {
		t.Helper()
		cmd := command(append([]string{"-addr", addr}, args...)...)
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if cmd.ProcessState == nil {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
			}
		}()
		var base string
		found, ready := false, false
		lines := bufio.NewScanner(out)
		for lines.Scan() {
			line := lines.Text()
			if i := strings.Index(line, "http://127.0.0.1:"); i >= 0 {
				base = line[i:]
			}
			if strings.Contains(line, expected) {
				found = true
			}
			if strings.Contains(line, "Ctrl+C") {
				ready = true
				break
			}
		}
		if !ready || !found || base == "" {
			t.Fatal("startup banner, rate or loopback URL missing")
		}
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Get(base)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || !bytes.Equal(body, index) {
			t.Fatal("the packaged site does not match its source")
		}
		if err := cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, out)
		if err := cmd.Wait(); err != nil {
			t.Fatal("stop", err)
		}
	}
	startStop(" 30 倍速")
	trial, err := os.ReadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	longTerm := filepath.Join(root, "data", "long-term.db")
	startStop(" 1 倍速", "-require-code", "-speed", "1", "-db", longTerm)
	runCheck("上次 1 倍速", "-check", "-db", longTerm)
	if after, err := os.ReadFile(data); err != nil || !bytes.Equal(trial, after) {
		t.Fatal("long-term host changed trial world")
	}
	startStop(" 1 倍速", "-speed", "1")
	runCheck("上次 1 倍速", "-check")
	startStop(" 1 倍速")
	runCheck("自检通过", "-doctor", "-addr", addr)
	before, err := os.ReadFile(data)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(root, "恢复.db")
	startStop(" 1 倍速", "-restore-from", data, "-db", copyPath)
	runCheck("存档检查通过", "-check", "-db", copyPath)
	if after, err := os.ReadFile(data); err != nil || !bytes.Equal(before, after) {
		t.Fatal("restore changed its source")
	}
	if files, err := os.ReadDir(other); err != nil || len(files) != 0 {
		t.Fatal("wrote into the launch directory")
	}
}

func testWindowsKit(t *testing.T, dir string, exe []byte) {
	t.Helper()
	z, err := zip.OpenReader(filepath.Join(dir, "wgjx-windows-x64.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 3 {
		t.Fatal("unexpected file count in Windows kit")
	}
	read := func(name string) []byte {
		t.Helper()
		f, err := z.Open("WGJX/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if !bytes.Equal(read("wgjx.exe"), exe) {
		t.Fatal("kit executable does not match the standalone build")
	}
	launcher := string(read("start-1x.cmd"))
	if !strings.Contains(launcher, `"%~dp0wgjx.exe" -require-code -speed 1 -db "%~dp0data\long-term.db"`+"\r\n") {
		t.Fatal("starter must use a separate world relative to its own directory")
	}
	if !bytes.Contains(read("README.txt"), []byte("start-1x.cmd")) {
		t.Fatal("missing usage instructions")
	}
}
