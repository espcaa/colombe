package static

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
)

//go:embed all:css js fonts
var Files embed.FS

var version = hash()

// changes when any of the files change
func hash() string {
	h := sha256.New()
	fs.WalkDir(Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := Files.ReadFile(path)
		h.Write(content)
		return err
	})
	return fmt.Sprintf("%x", h.Sum(nil)[:4])
}

func Path(file string) string {
	return "/static/" + version + "/" + file
}
