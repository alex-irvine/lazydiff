package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alex-irvine/lazydiff/diff"
	"github.com/alex-irvine/lazydiff/git"
	"github.com/alex-irvine/lazydiff/phase"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type fakeNotes map[string]phase.Walkthrough

func (f fakeNotes) Find(branch string) (phase.Walkthrough, bool) {
	walkthrough, ok := f[branch]
	return walkthrough, ok
}

func phaseTwoWalkthrough() phase.Walkthrough {
	return phase.Walkthrough{
		Title:   "Day edits copy progress",
		Summary: "Day edits now copy progress without scanning the task table.",
		Number:  2,
		Of:      3,
		Base:    "ticket",
		Head:    "ticket-phase-2",
		Notes:   map[string]string{"a.go": "`PromoteAsync` filters by `HotspotId`"},
	}
}

// modelOnPhaseBranch opens ticket-phase-2 from the branch selector and
// applies the refresh it triggers.
func modelOnPhaseBranch(t *testing.T, loader *fakeLoader) Model {
	t.Helper()
	model := newTestModel(loader, &fakeRunner{})
	model.notes = fakeNotes{"ticket-phase-2": phaseTwoWalkthrough()}
	model.termW, model.termH = 120, 40
	model.layout = ComputeLayout(120, 40)
	model.treeMode = TreeModeBranchSelector
	model.branchSelector = NewBranchSelector([]string{"main", "ticket-phase-2"}, "main", "main", nil)
	model.branchSelector.Move(1)
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("enter on a branch did not refresh")
	}
	model, _ = model.Update(cmd())
	return model
}

// paneText renders the notes pane 100 columns wide, so lines checked by the
// tests are not wrapped.
func paneText(model Model) string {
	return ansi.Strip(model.renderPhaseNotes(Rect{W: 100, H: model.layout.Agent.H}))
}

func TestPhaseBranchIsDiffedAgainstItsTicketBranch(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := modelOnPhaseBranch(t, loader)
	if len(loader.branchBases) != 1 || loader.branchBases[0] != "ticket" {
		t.Fatalf("bases = %q, want the ticket branch", loader.branchBases)
	}
	if model.phase == nil || model.phase.Head != "ticket-phase-2" {
		t.Fatalf("phase = %+v", model.phase)
	}
}

func TestBranchWithoutWalkthroughIsDiffedAgainstTheDefaultBranch(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := newTestModel(loader, &fakeRunner{})
	model.notes = fakeNotes{}
	model.treeMode = TreeModeBranchSelector
	model.branchSelector = NewBranchSelector([]string{"main", "feature"}, "main", "main", nil)
	model.branchSelector.Move(1)
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model, _ = model.Update(cmd())
	if len(loader.branchBases) != 1 || loader.branchBases[0] != "" || model.phase != nil {
		t.Fatalf("bases = %q, phase = %+v", loader.branchBases, model.phase)
	}
}

func TestBSwitchesBetweenTicketBranchAndDefaultBranch(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := modelOnPhaseBranch(t, loader)
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if cmd == nil || !model.againstMain {
		t.Fatal("b did not switch to the default branch")
	}
	model, _ = model.Update(cmd())
	model, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if cmd == nil || model.againstMain {
		t.Fatal("second b did not switch back to the ticket branch")
	}
	model, _ = model.Update(cmd())
	want := []string{"ticket", "", "ticket"}
	if strings.Join(loader.branchBases, ",") != strings.Join(want, ",") {
		t.Fatalf("bases = %q, want %q", loader.branchBases, want)
	}
	if model.phase == nil {
		t.Fatal("notes lost while diffing against the default branch")
	}
}

func TestBDoesNothingWithoutAWalkthrough(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := newTestModel(loader, &fakeRunner{})
	model.treeMode = TreeModeBranchDiff
	model.branchSelector = NewBranchSelector([]string{"main", "feature"}, "main", "main", nil)
	model.branchSelector.Select("feature")
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'b'}})
	if cmd != nil || model.againstMain || !strings.Contains(model.status, "no phase walkthrough") {
		t.Fatalf("cmd = %v, againstMain = %v, status = %q", cmd != nil, model.againstMain, model.status)
	}
}

func TestNotesPaneShowsPhaseAndEveryFileWithItsNote(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := modelOnPhaseBranch(t, loader)
	text := paneText(model)
	for _, want := range []string{
		"Phase notes",
		"Phase 2 of 3 · Day edits copy progress",
		"Day edits now copy progress",
		"▶ M a.go",
		"PromoteAsync filters by HotspotId",
		"A b.go",
		"no note in this phase",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("pane missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "`") {
		t.Fatalf("code span backticks were not removed:\n%s", text)
	}
}

func TestNotesPaneSaysWhatTheBranchIsDiffedAgainst(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := modelOnPhaseBranch(t, loader)
	model.snapshot.Base = "ticket...ticket-phase-2"
	if text := paneText(model); !strings.Contains(text, "Diffed against ticket branch ticket · b: default") {
		t.Fatalf("pane:\n%s", text)
	}
	model.againstMain = true
	model.snapshot.Base = "origin/main...ticket-phase-2"
	if text := paneText(model); !strings.Contains(text, "Diffed against origin/main · b: ticket branch") {
		t.Fatalf("pane:\n%s", text)
	}
}

func TestNotesPaneHintOutsideABranchView(t *testing.T) {
	model := newTestModel(&fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}, &fakeRunner{})
	model.layout = ComputeLayout(120, 40)
	if text := paneText(model); !strings.Contains(text, "Phase notes appear when you open a phase branch") {
		t.Fatalf("pane:\n%s", text)
	}
}

func TestNotesPaneSaysWhenABranchHasNoWalkthrough(t *testing.T) {
	model := newTestModel(&fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}, &fakeRunner{})
	model.layout = ComputeLayout(120, 40)
	model.treeMode = TreeModeBranchDiff
	if text := paneText(model); !strings.Contains(text, "No phase walkthrough for this branch") {
		t.Fatalf("pane:\n%s", text)
	}
}

// manyFilesModel is on a phase branch with 30 files, each with a note, in a
// terminal small enough that the notes pane cannot show them all.
func manyFilesModel(t *testing.T) Model {
	t.Helper()
	files := make([]diff.File, 30)
	notes := make(map[string]string, len(files))
	for i := range files {
		path := fmt.Sprintf("f%02d.go", i)
		files[i] = diff.File{ID: "file:" + path, Path: path, Status: diff.Modified}
		notes[path] = "note for " + path
	}
	snapshot := git.Snapshot{ID: "many", Mode: git.Branch, Files: files}
	walkthrough := phaseTwoWalkthrough()
	walkthrough.Notes = notes
	loader := &fakeLoader{snapshots: []git.Snapshot{snapshot}, branchSnapshots: map[string]git.Snapshot{"ticket-phase-2": snapshot}}
	model := newTestModel(loader, &fakeRunner{})
	model.notes = fakeNotes{"ticket-phase-2": walkthrough}
	model, _ = model.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	model.treeMode = TreeModeBranchSelector
	model.branchSelector = NewBranchSelector([]string{"main", "ticket-phase-2"}, "main", "main", nil)
	model.branchSelector.Move(1)
	model, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model, _ = model.Update(cmd())
	return model
}

func pressKeys(model Model, keys string, times int) Model {
	for i := 0; i < times; i++ {
		model, _ = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(keys)})
	}
	return model
}

func TestNotesPaneFollowsTheTreeCursor(t *testing.T) {
	model := manyFilesModel(t)
	if text := paneText(model); !strings.Contains(text, "Phase 2 of 3") || !strings.Contains(text, "▶ M f00.go") {
		t.Fatalf("first screen should show the header and the first file:\n%s", text)
	}
	model = pressKeys(model, "j", 20)
	text := paneText(model)
	if !strings.Contains(text, "▶ M f20.go") || !strings.Contains(text, "note for f20.go") {
		t.Fatalf("pane did not follow the cursor to f20.go:\n%s", text)
	}
	if strings.Contains(text, "f00.go") {
		t.Fatalf("pane still shows the first file:\n%s", text)
	}
	model = pressKeys(model, "k", 20)
	if text := paneText(model); !strings.Contains(text, "Phase 2 of 3") || !strings.Contains(text, "▶ M f00.go") {
		t.Fatalf("pane did not follow the cursor back to the top:\n%s", text)
	}
}

func TestNotesPaneScrollsWithJKWhenFocusedAndRealignsOnTreeMove(t *testing.T) {
	model := manyFilesModel(t)
	model = pressKeys(model, "3", 1)
	model = pressKeys(model, "j", 200)
	text := paneText(model)
	if !strings.Contains(text, "note for f29.go") || strings.Contains(text, "Phase 2 of 3") {
		t.Fatalf("j in the notes pane did not scroll to the end:\n%s", text)
	}
	model = pressKeys(model, "k", 1)
	if model.notesScroll == 0 {
		t.Fatal("k at the bottom did not move up at once")
	}
	model = pressKeys(model, "g", 1)
	if text := paneText(model); !strings.Contains(text, "Phase 2 of 3") {
		t.Fatalf("g did not return to the top:\n%s", text)
	}
	model = pressKeys(model, "G", 1)
	model = pressKeys(model, "1", 1)
	model = pressKeys(model, "j", 1)
	if text := paneText(model); !strings.Contains(text, "▶ M f01.go") || !strings.Contains(text, "Phase 2 of 3") {
		t.Fatalf("moving the tree cursor did not bring the pane back to the selected file:\n%s", text)
	}
}

func TestPRDiffShowsTheWalkthroughForItsHeadBranch(t *testing.T) {
	loader := &fakeLoader{snapshots: []git.Snapshot{makeSnapshot("one")}}
	model := modelInPRDiff(t, loader, &fakePRReviewer{})
	walkthrough := phaseTwoWalkthrough()
	walkthrough.Head = "feat-login"
	model.notes = fakeNotes{"feat-login": walkthrough}
	msg := model.openSelectedPRCmd()()
	loaded, ok := msg.(prDiffLoadedMsg)
	if !ok || loaded.Phase == nil || loaded.Phase.Title != walkthrough.Title {
		t.Fatalf("msg = %+v", msg)
	}
	model, _ = model.Update(loaded)
	// The cached diff is served again on the next open; the notes must come too.
	loaded, _ = model.openSelectedPRCmd()().(prDiffLoadedMsg)
	if loaded.Phase == nil {
		t.Fatal("cached PR diff came back without its notes")
	}
}

func TestStyleCodeSpansCarryAcrossLines(t *testing.T) {
	lines := styleCodeSpans([]string{"calls `Promote", "Async` then stops"})
	if got := ansi.Strip(strings.Join(lines, "|")); got != "calls Promote|Async then stops" {
		t.Fatalf("lines = %q", got)
	}
}

func TestTreeFilesIncludeCollapsedFoldersInTreeOrder(t *testing.T) {
	tree := NewTree([]diff.File{
		{ID: "file:z", Path: "z.go"},
		{ID: "file:b", Path: "pkg/b.go"},
		{ID: "file:a", Path: "pkg/a.go"},
	})
	tree.Toggle() // collapse pkg/
	var paths []string
	for _, file := range tree.Files() {
		paths = append(paths, file.Path)
	}
	if strings.Join(paths, ",") != "z.go,pkg/a.go,pkg/b.go" {
		t.Fatalf("paths = %q", paths)
	}
}
