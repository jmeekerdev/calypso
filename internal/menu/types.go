package menu

import (
	"bytes"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// DirectoryType and unknown are types of what has no name to tell.
const (
	DirectoryType = "inode/directory"
	unknown       = "application/octet-stream"
)

// types are those of files that people usually have.
var types = map[string]string{
	"7z": "application/x-7z-compressed", "aac": "audio/aac", "avi": "video/x-msvideo", "avif": "image/avif", "bmp": "image/bmp", "bz2": "application/x-bzip2",
	"c": "text/x-csrc", "conf": "text/plain", "cpp": "text/x-c++src", "css": "text/css", "csv": "text/csv", "deb": "application/vnd.debian.binary-package",
	"doc": "application/msword", "docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"epub": "application/epub+zip", "flac": "audio/flac", "gif": "image/gif", "go": "text/x-go", "gz": "application/gzip", "h": "text/x-chdr",
	"heic": "image/heic", "htm": "text/html", "html": "text/html", "ico": "image/vnd.microsoft.icon", "ics": "text/calendar", "iso": "application/vnd.efi.iso",
	"jpeg": "image/jpeg", "jpg": "image/jpeg", "js": "text/javascript", "json": "application/json", "jxl": "image/jxl", "log": "text/plain",
	"m4a": "audio/mp4", "md": "text/markdown", "mkv": "video/x-matroska", "mov": "video/quicktime", "mp3": "audio/mpeg", "mp4": "video/mp4",
	"odp": "application/vnd.oasis.opendocument.presentation", "ods": "application/vnd.oasis.opendocument.spreadsheet",
	"odt": "application/vnd.oasis.opendocument.text", "oga": "audio/ogg", "ogg": "audio/ogg", "ogv": "video/ogg", "opus": "audio/ogg",
	"otf": "font/otf", "pdf": "application/pdf", "png": "image/png", "ppt": "application/vnd.ms-powerpoint",
	"pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation", "py": "text/x-python", "rar": "application/vnd.rar",
	"rs": "text/rust", "rtf": "application/rtf", "sh": "application/x-shellscript", "svg": "image/svg+xml", "tar": "application/x-tar",
	"tif": "image/tiff", "tiff": "image/tiff", "toml": "application/toml", "torrent": "application/x-bittorrent", "ts": "video/mp2t", "ttf": "font/ttf",
	"txt": "text/plain", "vcf": "text/vcard", "wav": "audio/vnd.wave", "webm": "video/webm", "webp": "image/webp", "woff2": "font/woff2",
	"xls": "application/vnd.ms-excel", "xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "xml": "application/xml",
	"xz": "application/x-xz", "yaml": "application/yaml", "yml": "application/yaml", "zip": "application/zip", "zst": "application/zstd",
}

// TypeByName returns nothing if the name does not tell.
func TypeByName(name string) string {
	return types[strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))]
}

// TypeOf also looks at the beginning of the content.
func TypeOf(name string, start []byte) string {
	if kind := TypeByName(name); kind != "" {
		return kind
	}
	// The last character may be cut off.
	for range utf8.UTFMax - 1 {
		if utf8.Valid(start) || len(start) == 0 {
			break
		}
		start = start[:len(start)-1]
	}
	if utf8.Valid(start) && !bytes.Contains(start, []byte{0}) {
		return "text/plain"
	}
	return unknown
}
