package prompt

import (
	"strings"
	"testing"
)

func testSources(commitMessage, prDescription string) Sources {
	return Sources{CommitMessage: commitMessage, PRDescription: prDescription}
}

func TestParseRejectsUnknownPlaceholder(t *testing.T) {
	_, err := Parse(testSources("{{unknown}} {{staged_diff}}", "{{branch_diff}}"))
	if err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseRejectsRemovedExplainerPlaceholders(t *testing.T) {
	_, err := Parse(testSources("{{staged_diff}} {{selected_diff}}", "{{branch_diff}}"))
	if err == nil || !strings.Contains(err.Error(), "selected_diff") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseRejectsMissingPRDescriptionRequiredField(t *testing.T) {
	_, err := Parse(testSources("{{staged_diff}}", "{{branch}}"))
	if err == nil || !strings.Contains(err.Error(), "branch_diff") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseRejectsMalformedTemplate(t *testing.T) {
	_, err := Parse(testSources("{{staged_diff}", "{{branch_diff}}"))
	if err == nil || !strings.Contains(err.Error(), "malformed") {
		t.Fatalf("error = %v", err)
	}
}

func TestRenderKeepsLiteralBracesInDiffText(t *testing.T) {
	templates, err := Parse(testSources("Repo={{repository}}\n{{staged_diff}}", "{{branch_diff}}"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := templates.RenderCommitMessage(Context{Repository: "/tmp/repo", StagedDiff: "+x := \"{{literal}}\"\n"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/tmp/repo") || !strings.Contains(out, "{{literal}}") {
		t.Fatalf("commit prompt = %q", out)
	}
}

func TestRenderCommitMessageAndPRDescription(t *testing.T) {
	templates, err := Parse(Sources{
		CommitMessage: "Ticket={{ticket}}\n{{staged_diff}}",
		PRDescription: "Branch={{branch}} Base={{base_branch}}\n{{branch_diff}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := Context{
		StagedDiff: "+new line\n",
		BranchDiff: "+branch change\n",
		Ticket:     "869d6rn69",
		Branch:     "feature/869d6rn69-thing",
		BaseBranch: "main",
	}
	commitMessage, err := templates.RenderCommitMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(commitMessage, "Ticket=869d6rn69") || !strings.Contains(commitMessage, "+new line") {
		t.Fatalf("commit message = %q", commitMessage)
	}
	prDescription, err := templates.RenderPRDescription(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(prDescription, "Branch=feature/869d6rn69-thing") || !strings.Contains(prDescription, "Base=main") || !strings.Contains(prDescription, "+branch change") {
		t.Fatalf("pr description = %q", prDescription)
	}
}

func TestParseRejectsMissingCommitMessageRequiredField(t *testing.T) {
	_, err := Parse(Sources{
		CommitMessage: "no placeholder here",
		PRDescription: "{{branch_diff}}",
	})
	if err == nil || !strings.Contains(err.Error(), "staged_diff") {
		t.Fatalf("error = %v", err)
	}
}
