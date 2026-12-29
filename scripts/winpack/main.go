// Command winpack creates the optional Windows starter kit. Use an explicit
// allowlist so a build beside an existing world cannot include private files.
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"log"
	"os"
	"path/filepath"
)

//go:embed start-admin.cmd
var launch []byte

//go:embed README.txt
var guide []byte

func crlf(data []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
}

func pack(dir string) error {
	path := filepath.Join(dir, "wgjx.exe")
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	exe, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var output bytes.Buffer
	z := zip.NewWriter(&output)
	for _, item := range []struct {
		name string
		data []byte
	}{
		{"wgjx.exe", exe},
		{"start-admin.cmd", crlf(launch)},
		{"README.txt", append([]byte("\xef\xbb\xbf"), crlf(guide)...)},
	} {
		f, err := z.CreateHeader(&zip.FileHeader{Name: "WGJX/" + item.name, Method: zip.Deflate, Modified: info.ModTime().UTC()})
		if err != nil {
			return err
		}
		if _, err = f.Write(item.data); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "wgjx-windows-x64.zip"), output.Bytes(), 0644)
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: winpack <release-directory>")
	}
	if err := pack(os.Args[1]); err != nil {
		log.Fatal("Windows 开服包构建失败 ", err)
	}
}
