package migrate

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// iconSizes are the pictures of an icon file to take, by their types and best first: 256 pixels, which a tile of the screen shows sharply, then what is near it.
var iconSizes = []string{"ic08", "ic13", "ic07", "ic14", "ic09", "ic10"}

// Icon gives the icon of the app of s as a PNG, read out of the app where one of the folders of apps holds it.
// It gives nil where the app is not installed or its icon is not one to read, as on a system that is not macOS.
// The icon is read from the user's own copy of the app, so that PixelRow ships the artwork of none.
func (s Source) Icon(apps ...string) []byte {
	for _, dir := range apps {
		contents := filepath.Join(dir, s.bundle+".app", "Contents")
		info, err := readPlist(filepath.Join(contents, "Info.plist"))
		if err != nil {
			continue
		}
		dict, _ := info.(map[string]any)
		name := text(dict, "CFBundleIconFile")
		if name == "" {
			continue
		}
		if !strings.HasSuffix(name, ".icns") {
			name += ".icns"
		}
		data, err := os.ReadFile(filepath.Join(contents, "Resources", filepath.Base(name)))
		if err != nil {
			continue
		}
		if png := iconPNG(data); png != nil {
			return png
		}
	}
	return nil
}

// iconPNG picks a picture out of an icon file of macOS, which holds the icon at several sizes, each under a type of four letters.
func iconPNG(data []byte) []byte {
	if len(data) < 8 || string(data[:4]) != "icns" {
		return nil
	}
	var best []byte
	rank := len(iconSizes)
	for at := 8; at+8 <= len(data); {
		size := int(binary.BigEndian.Uint32(data[at+4:]))
		if size < 8 || size > len(data)-at {
			break
		}
		body := data[at+8 : at+size]
		// The larger pictures are PNG files as they are, or JPEG 2000 in an old icon, which is passed over.
		if i := slices.Index(iconSizes, string(data[at:at+4])); i >= 0 && i < rank && bytes.HasPrefix(body, []byte("\x89PNG")) {
			best, rank = body, i
		}
		at += size
	}
	return best
}
