package detect

import (
	"path"
	"strings"
)

// Kind classifies a file by extension.
type Kind string

const (
	KindModel   Kind = "model"
	KindArchive Kind = "archive"
	KindImage   Kind = "image"
	KindVideo   Kind = "video"
	KindOther   Kind = "other"
)

// KindOf classifies name by its extension, case-insensitively.
func KindOf(name string) Kind {
	switch strings.ToLower(path.Ext(name)) {
	case ".stl", ".obj":
		return KindModel
	case ".zip":
		return KindArchive
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".avif":
		return KindImage
	case ".mp4", ".m4v", ".webm", ".mov":
		return KindVideo
	}
	return KindOther
}
