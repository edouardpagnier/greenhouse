package conversation

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// File is a document that Claude worked on or talked about, as found on disk.
type File struct {
	Path string `json:"path"`
	Name string `json:"name"`
	// Kind is pdf, doc, sheet, slides, image, text, web or media.
	Kind string `json:"kind"`
	// Modified changes when the file does, in nanoseconds.
	Modified int64 `json:"modified"`
}

// kinds lists what may be opened from the conversation: documents only. A
// program, a script or an app could run when opened, and is never offered.
var kinds = map[string]string{
	".pdf": "pdf",
	".doc": "doc", ".docx": "doc", ".odt": "doc", ".rtf": "doc", ".pages": "doc",
	".xls": "sheet", ".xlsx": "sheet", ".ods": "sheet", ".numbers": "sheet", ".csv": "sheet", ".tsv": "sheet",
	".ppt": "slides", ".pptx": "slides", ".odp": "slides", ".key": "slides",
	".png": "image", ".jpg": "image", ".jpeg": "image", ".gif": "image", ".heic": "image", ".webp": "image", ".svg": "image", ".tif": "image", ".tiff": "image",
	".txt": "text", ".md": "text",
	".html": "web", ".htm": "web",
	".mp3": "media", ".m4a": "media", ".wav": "media", ".mp4": "media", ".mov": "media",
}

// kindOf returns the kind of a document, or "" for anything else.
func kindOf(path string) string { return kinds[strings.ToLower(filepath.Ext(path))] }

// maxFiles bounds the documents shown under one item.
const maxFiles = 8

// Tools whose file is shown.
var fileTools = map[string]bool{"Read": true, "Write": true, "Edit": true, "MultiEdit": true, "NotebookEdit": true}

var (
	codeSpan = regexp.MustCompile("`([^`\n]{3,300})`")
	linkTo   = regexp.MustCompile(`\]\(<?([^)\s>]{3,300})>?\)`)
	bare     = regexp.MustCompile(`(?:^|[\s(\["'])((?:~|\.{1,2})?/?[^\s()\[\]"'<>*` + "`" + `]{1,300}\.[A-Za-z0-9]{2,7})`)
)

// mentioned returns the documents named in a text.
func mentioned(text string) []string {
	type found struct {
		at   int
		path string
	}
	var all []found
	for _, re := range []*regexp.Regexp{codeSpan, linkTo, bare} {
		for _, m := range re.FindAllStringSubmatchIndex(text, 50) {
			s := strings.TrimRight(strings.TrimSpace(text[m[2]:m[3]]), ".,;:!?")
			if strings.HasPrefix(s, "file://") {
				if u, err := url.Parse(s); err == nil {
					s = u.Path
				}
			} else if strings.Contains(s, "://") {
				continue
			}
			if kindOf(s) == "" {
				continue
			}
			all = append(all, found{m[2], s})
			if re == bare {
				// A full path may hold spaces, as in Application Support: the
				// words before are tried too.
				for _, start := range spacedStarts(text, m[2]) {
					all = append(all, found{start, strings.TrimRight(text[start:m[2]], " ") + " " + s})
				}
			}
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return a.at - b.at })
	out := make([]string, len(all))
	for i, f := range all {
		out[i] = f.path
	}
	return out
}

// spacedStarts returns where a full path written before end, on the same line
// and with at most a few spaces, may start.
func spacedStarts(text string, end int) []int {
	var out []int
	spaces := 0
	for i := end - 1; i >= 0 && end-i < 300 && text[i] != '\n'; i-- {
		if text[i] == ' ' {
			if spaces++; spaces > 4 {
				break
			}
			continue
		}
		if (text[i] == '/' || strings.HasPrefix(text[i:], "~/")) && i < end-1 && (i == 0 || strings.ContainsRune(" \t\n(\"':", rune(text[i-1]))) && spaces > 0 {
			out = append(out, i)
		}
	}
	return out
}

// tempDirs are temporary folders.
var tempDirs = []string{"/tmp/", "/private/tmp/", "/var/folders/", "/private/var/folders/", filepath.Clean(os.TempDir()) + "/"}

// temporary tells a file of a temporary folder: a draft that the user did not
// ask for. Images there are shown: they are previews of Claude's work.
func temporary(path string) bool {
	return kindOf(path) != "image" && InTemp(path)
}

// InTemp tells a path in a temporary folder, which the system empties.
func InTemp(path string) bool {
	for _, dir := range tempDirs {
		if strings.HasPrefix(path, dir) {
			return true
		}
	}
	return false
}

// absolute resolves a path written in the session, or returns "".
func absolute(p, cwd, home string) string {
	switch {
	case p == "~" || strings.HasPrefix(p, "~/"):
		if home == "" {
			return ""
		}
		p = filepath.Join(home, p[1:])
	case !filepath.IsAbs(p):
		if cwd == "" || !filepath.IsAbs(cwd) {
			return ""
		}
		p = filepath.Join(cwd, p)
	}
	return filepath.Clean(p)
}

// Document returns the file if it is a document that exists, as a regular file
// once links are followed.
func Document(path string) (File, bool) { return document(path) }

// document returns the file if it is a document that exists, as a regular file
// once links are followed.
func document(path string) (File, bool) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil || kindOf(path) == "" || kindOf(real) == "" {
		return File{}, false
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() {
		return File{}, false
	}
	return File{Path: path, Name: filepath.Base(path), Kind: kindOf(path), Modified: info.ModTime().UnixNano()}, true
}

// maxImage bounds an image shown in the conversation.
const maxImage = 20 << 20

var imageTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
	".svg": "image/svg+xml", ".heic": "image/heic", ".tif": "image/tiff", ".tiff": "image/tiff",
}

// ImageType returns the type of an image file, or "".
func ImageType(path string) string { return imageTypes[strings.ToLower(filepath.Ext(path))] }

// Image returns an image that the conversation of the topic shows, and its type.
func (s *Service) Image(topicID, path string) ([]byte, string, error) {
	s.mu.Lock()
	ok := s.topic(topicID).offered[path]
	s.mu.Unlock()
	mime := imageTypes[strings.ToLower(filepath.Ext(path))]
	if !ok || mime == "" {
		return nil, "", ErrNotOffered
	}
	f, ok := document(path)
	if !ok {
		return nil, "", errors.New("the image is no longer there")
	}
	real, _ := filepath.EvalSymlinks(f.Path)
	if info, err := os.Stat(real); err != nil || info.Size() > maxImage {
		return nil, "", errors.New("the image is too large to show")
	}
	b, err := os.ReadFile(real)
	return b, mime, err
}

// ErrNotOffered means that the conversation never showed this file.
var ErrNotOffered = errors.New("this file is not in the conversation")
