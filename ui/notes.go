package ui

import (
	"fmt"
	"strings"

	"github.com/alex-irvine/lazydiff/delta"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// The notes pane shows the phase walkthrough for the branch on screen: the
// phase's title and summary, then every changed file in tree order with its
// note. The file under the tree cursor is highlighted and scrolled into view,
// so both panes point at the same file.

var (
	notesTitleStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("42")).Bold(true)
	notesHeaderStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)
	notesDimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	notesTextStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	notesCodeStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("180"))
	notesPathStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	notesSelectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("51")).Bold(true)
)

// notesLayout is the pane's content wrapped to the pane width. Rows
// selStart..selEnd-1 hold the entry of the file under the tree cursor (or the
// first file in the folder under it); selEnd is 0 when there is none.
type notesLayout struct {
	lines            []string
	selStart, selEnd int
}

func (m Model) renderPhaseNotes(r Rect) string {
	displayLines := []string{delta.Truncate(notesTitleStyle.Render("[3] Phase notes"), max(1, r.W-2))}
	layout := m.phaseNotesLayout(max(10, r.W-4))
	rows := max(0, r.H-3)
	start := m.notesStart(layout, rows)
	for i := start; i < len(layout.lines) && i < start+rows; i++ {
		displayLines = append(displayLines, delta.Truncate(layout.lines[i], max(1, r.W-4)))
	}
	return box(r, strings.Join(padLines(displayLines, r.H-2), "\n"), m.focus == FocusNotes)
}

func (m Model) phaseNotesLayout(width int) notesLayout {
	var layout notesLayout
	add := func(style lipgloss.Style, text string, indent int) {
		for _, line := range wrapText(text, width-indent) {
			layout.lines = append(layout.lines, strings.Repeat(" ", indent)+style.Render(line))
		}
	}
	if m.phase == nil {
		switch m.treeMode {
		case TreeModeBranchDiff, TreeModeWorktreeDiff, TreeModePRDiff:
			add(notesDimStyle, "No phase walkthrough for this branch.", 0)
			add(notesDimStyle, "Notes come from ~/.cache/tmp/<worktree>-phase-<N>-walkthrough.json files whose head is this branch.", 0)
		default:
			add(notesDimStyle, "Phase notes appear when you open a phase branch from the branch, worktree or PR list ([ and ]).", 0)
		}
		return layout
	}
	walkthrough := m.phase
	header := walkthrough.Title
	switch {
	case walkthrough.Number > 0 && walkthrough.Of > 0:
		header = fmt.Sprintf("Phase %d of %d · %s", walkthrough.Number, walkthrough.Of, walkthrough.Title)
	case walkthrough.Number > 0:
		header = fmt.Sprintf("Phase %d · %s", walkthrough.Number, walkthrough.Title)
	}
	add(notesHeaderStyle, header, 0)
	if line := m.diffBaseLine(); line != "" {
		add(notesDimStyle, line, 0)
	}
	if walkthrough.Summary != "" {
		layout.lines = append(layout.lines, styleCodeSpans(wrapText(walkthrough.Summary, width))...)
	}
	selectedID, onFile := m.tree.SelectedFileID()
	for _, file := range m.tree.Files() {
		layout.lines = append(layout.lines, "")
		start := len(layout.lines)
		selected := file.ID == selectedID
		prefix, pathStyle := "  ", notesPathStyle
		if selected && onFile {
			prefix, pathStyle = "▶ ", notesSelectedStyle
		}
		letter, color := fileStatusGlyph(file.Status)
		glyph := lipgloss.NewStyle().Foreground(color).Render(letter)
		for i, line := range wrapText(file.DisplayPath(), width-4) {
			lead := "    "
			if i == 0 {
				lead = prefix + glyph + " "
			}
			layout.lines = append(layout.lines, lead+pathStyle.Render(line))
		}
		if note := walkthrough.Note(file.DisplayPath()); note != "" {
			for _, line := range styleCodeSpans(wrapText(note, width-4)) {
				layout.lines = append(layout.lines, "    "+line)
			}
		} else {
			add(notesDimStyle, "no note in this phase", 4)
		}
		if selected {
			layout.selStart, layout.selEnd = start, len(layout.lines)
		}
	}
	return layout
}

// diffBaseLine says what the branch on screen is diffed against and what b
// switches to. A PR's base is set by GitHub, so it has none.
func (m Model) diffBaseLine() string {
	if m.treeMode != TreeModeBranchDiff && m.treeMode != TreeModeWorktreeDiff {
		return ""
	}
	base, _, _ := strings.Cut(m.snapshot.Base, "...")
	if base == "" {
		return ""
	}
	if m.againstMain || m.phase.Base == "" {
		if m.phase.Base == "" {
			return "Diffed against " + base
		}
		return "Diffed against " + base + " · b: ticket branch " + m.phase.Base
	}
	return "Diffed against ticket branch " + base + " · b: default branch"
}

// notesStart is the first row shown. The pane starts at the top while the
// selected file's entry fits on the first screen; past that, the entry is
// pinned to the top of the pane. j/k in the pane shift that by notesScroll.
func (m Model) notesStart(layout notesLayout, rows int) int {
	last := max(0, len(layout.lines)-rows)
	return min(max(0, notesAutoStart(layout, rows)+m.notesScroll), last)
}

func notesAutoStart(layout notesLayout, rows int) int {
	if layout.selEnd == 0 || layout.selEnd <= rows {
		return 0
	}
	return min(layout.selStart, max(0, len(layout.lines)-rows))
}

// scrollNotes moves the pane by delta rows from where it is now.
func (m Model) scrollNotes(delta int) Model {
	layout, rows := m.phaseNotesLayout(max(10, m.layout.Agent.W-4)), max(0, m.layout.Agent.H-3)
	return m.setNotesStart(layout, rows, m.notesStart(layout, rows)+delta)
}

// scrollNotesTo jumps the pane to row; -1 means the bottom.
func (m Model) scrollNotesTo(row int) Model {
	layout, rows := m.phaseNotesLayout(max(10, m.layout.Agent.W-4)), max(0, m.layout.Agent.H-3)
	if row < 0 {
		row = len(layout.lines)
	}
	return m.setNotesStart(layout, rows, row)
}

// setNotesStart stores the offset from the automatic position that shows
// row first, kept within the content so the next j/k moves at once.
func (m Model) setNotesStart(layout notesLayout, rows, row int) Model {
	auto := notesAutoStart(layout, rows)
	row = min(max(0, row), max(0, len(layout.lines)-rows))
	m.notesScroll = row - auto
	return m
}

// wrapText word-wraps plain text to width cells, breaking a word only when it
// is longer than a line; "/" is a break point so long paths wrap at folders.
func wrapText(text string, width int) []string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return nil
	}
	return strings.Split(ansi.Wrap(text, max(1, width), "/"), "\n")
}

// styleCodeSpans colors `code` spans and drops their backticks. A span can
// continue onto the next line, so the open/closed state carries across lines.
func styleCodeSpans(lines []string) []string {
	inCode := false
	styled := make([]string, len(lines))
	for i, line := range lines {
		var out strings.Builder
		for j, part := range strings.Split(line, "`") {
			if j > 0 {
				inCode = !inCode
			}
			if part == "" {
				continue
			}
			if inCode {
				out.WriteString(notesCodeStyle.Render(part))
			} else {
				out.WriteString(notesTextStyle.Render(part))
			}
		}
		styled[i] = out.String()
	}
	return styled
}
