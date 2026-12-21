package phase

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSpec(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const phaseOneSpec = `{
  "title": "Swimlanes create the typed name once",
  "phase": {"number": 1, "of": 2},
  "base": "bug/CU-abc123-swimlane",
  "head": "bug/CU-abc123-swimlane-phase-1",
  "summary": "A + click now creates the full typed name once.",
  "files": {"src/a.tsx": "create reads the name at the press", "src/b.tsx": "wiring"}
}`

func TestFindReturnsWalkthroughWhoseHeadMatchesBranch(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "swimlane-phase-1-walkthrough.json", phaseOneSpec)
	walkthrough, ok := NewFinder(dir).Find("bug/CU-abc123-swimlane-phase-1")
	if !ok {
		t.Fatal("walkthrough not found")
	}
	if walkthrough.Base != "bug/CU-abc123-swimlane" || walkthrough.Number != 1 || walkthrough.Of != 2 {
		t.Fatalf("walkthrough = %+v", walkthrough)
	}
	if walkthrough.Note("src/a.tsx") != "create reads the name at the press" || walkthrough.Note("missing.go") != "" {
		t.Fatalf("notes = %+v", walkthrough.Notes)
	}
}

func TestFindIgnoresOtherBranchesAndOtherFileNames(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "swimlane-phase-1-walkthrough.json", phaseOneSpec)
	writeSpec(t, dir, "notes.json", `{"head": "feature"}`)
	finder := NewFinder(dir)
	if _, ok := finder.Find("bug/CU-abc123-swimlane"); ok {
		t.Fatal("ticket branch matched a phase walkthrough")
	}
	if _, ok := finder.Find("feature"); ok {
		t.Fatal("a file outside the walkthrough name pattern was read")
	}
	if _, ok := finder.Find(""); ok {
		t.Fatal("empty branch matched")
	}
}

func TestFindSkipsInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	writeSpec(t, dir, "broken-phase-1-walkthrough.json", `{"head": `)
	writeSpec(t, dir, "swimlane-phase-1-walkthrough.json", phaseOneSpec)
	if _, ok := NewFinder(dir).Find("bug/CU-abc123-swimlane-phase-1"); !ok {
		t.Fatal("a broken file stopped the lookup")
	}
}

func TestFindPrefersMostRecentlyWrittenMatch(t *testing.T) {
	dir := t.TempDir()
	old := writeSpec(t, dir, "old-phase-1-walkthrough.json", phaseOneSpec)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	writeSpec(t, dir, "new-phase-1-walkthrough.json", `{"title": "newer", "head": "bug/CU-abc123-swimlane-phase-1", "files": {}}`)
	walkthrough, ok := NewFinder(dir).Find("bug/CU-abc123-swimlane-phase-1")
	if !ok || walkthrough.Title != "newer" {
		t.Fatalf("walkthrough = %+v, found = %v", walkthrough, ok)
	}
}

func TestFindRereadsAFileAfterItChanges(t *testing.T) {
	dir := t.TempDir()
	path := writeSpec(t, dir, "swimlane-phase-1-walkthrough.json", phaseOneSpec)
	finder := NewFinder(dir)
	if _, ok := finder.Find("bug/CU-abc123-swimlane-phase-1"); !ok {
		t.Fatal("walkthrough not found")
	}
	writeSpec(t, dir, "swimlane-phase-1-walkthrough.json", `{"title": "rewritten after review", "head": "bug/CU-abc123-swimlane-phase-1", "files": {}}`)
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	walkthrough, ok := finder.Find("bug/CU-abc123-swimlane-phase-1")
	if !ok || walkthrough.Title != "rewritten after review" {
		t.Fatalf("walkthrough = %+v", walkthrough)
	}
}

func TestFindForgetsADeletedFile(t *testing.T) {
	dir := t.TempDir()
	path := writeSpec(t, dir, "swimlane-phase-1-walkthrough.json", phaseOneSpec)
	finder := NewFinder(dir)
	if _, ok := finder.Find("bug/CU-abc123-swimlane-phase-1"); !ok {
		t.Fatal("walkthrough not found")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := finder.Find("bug/CU-abc123-swimlane-phase-1"); ok {
		t.Fatal("deleted walkthrough still found")
	}
}
