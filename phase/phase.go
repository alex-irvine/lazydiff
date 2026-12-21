// Package phase reads the phase walkthrough files that super-mezzanine saves
// when a phase closes, so the UI can show what changed in each file and why
// next to the diff.
//
// A walkthrough is saved as ~/.cache/tmp/<worktree>-phase-<N>-walkthrough.json.
// Its "head" field is the phase branch it describes and its "base" field is the
// ticket branch the phase merges into at sign-off; "files" maps each changed
// path to a one-line note.
package phase

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Pattern is the file name every phase walkthrough is saved under.
const Pattern = "*-phase-*-walkthrough.json"

type Walkthrough struct {
	Path    string
	Title   string
	Summary string
	Number  int
	Of      int
	// Base is the ticket branch: the branch the phase merges into at sign-off.
	Base string
	// Head is the phase branch the walkthrough describes.
	Head string
	// Notes maps a changed file's path to what edit is in it and why.
	Notes map[string]string
}

// Note returns the note for path, or "" when the walkthrough has none.
func (w Walkthrough) Note(path string) string {
	return w.Notes[path]
}

type spec struct {
	Title string `json:"title"`
	Phase struct {
		Number int `json:"number"`
		Of     int `json:"of"`
	} `json:"phase"`
	Base    string            `json:"base"`
	Head    string            `json:"head"`
	Summary string            `json:"summary"`
	Files   map[string]string `json:"files"`
}

// DefaultDir is where super-mezzanine saves walkthroughs: ~/.cache/tmp.
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".cache", "tmp")
}

// Finder looks up the walkthrough for a branch. It is called on every
// refresh, so it keeps each parsed file and reads it again only when its size
// or modification time changes. Safe for concurrent use.
type Finder struct {
	Dir string

	mu    sync.Mutex
	files map[string]cachedFile
}

type cachedFile struct {
	modTime     time.Time
	size        int64
	walkthrough Walkthrough
	valid       bool
}

func NewFinder(dir string) *Finder {
	return &Finder{Dir: dir}
}

// Find returns the walkthrough whose head is branch. When several match (a
// phase redone under the same branch name), the most recently written wins.
// Files that are not valid walkthrough JSON are skipped.
func (f *Finder) Find(branch string) (Walkthrough, bool) {
	branch = strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	if f == nil || f.Dir == "" || branch == "" {
		return Walkthrough{}, false
	}
	paths, err := filepath.Glob(filepath.Join(f.Dir, Pattern))
	if err != nil {
		return Walkthrough{}, false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	seen := make(map[string]cachedFile, len(paths))
	var best Walkthrough
	var bestTime time.Time
	found := false
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			continue
		}
		entry, ok := f.files[path]
		if !ok || !entry.modTime.Equal(info.ModTime()) || entry.size != info.Size() {
			entry = cachedFile{modTime: info.ModTime(), size: info.Size()}
			entry.walkthrough, entry.valid = read(path)
		}
		seen[path] = entry
		if !entry.valid || entry.walkthrough.Head != branch {
			continue
		}
		if !found || entry.modTime.After(bestTime) {
			best, bestTime, found = entry.walkthrough, entry.modTime, true
		}
	}
	// Replacing the map drops files that were deleted since the last call.
	f.files = seen
	return best, found
}

func read(path string) (Walkthrough, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Walkthrough{}, false
	}
	var s spec
	if err := json.Unmarshal(data, &s); err != nil || s.Head == "" {
		return Walkthrough{}, false
	}
	return Walkthrough{
		Path:    path,
		Title:   s.Title,
		Summary: s.Summary,
		Number:  s.Phase.Number,
		Of:      s.Phase.Of,
		Base:    s.Base,
		Head:    strings.TrimPrefix(s.Head, "refs/heads/"),
		Notes:   s.Files,
	}, true
}
