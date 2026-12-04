package tool

import "testing"

func TestSafeNotepad_Clone(t *testing.T) {
	orig := NewSafeNotepad()
	orig.Set("key1", "val1")

	cloned := orig.Clone()
	cloned.Set("key2", "val2")
	cloned.Set("key1", "modified")

	// Original should be unaffected.
	if v, ok := orig.Get("key2"); ok {
		t.Errorf("original should not have key2, got %q", v)
	}
	if v, _ := orig.Get("key1"); v != "val1" {
		t.Errorf("original key1 should be val1, got %q", v)
	}
	// Clone should have both.
	if v, _ := cloned.Get("key1"); v != "modified" {
		t.Errorf("clone key1 should be modified, got %q", v)
	}
	if v, _ := cloned.Get("key2"); v != "val2" {
		t.Errorf("clone key2 should be val2, got %q", v)
	}
}

func TestSafeReadFiles_Clone(t *testing.T) {
	orig := NewSafeReadFiles()
	orig.Mark("/a.go")

	cloned := orig.Clone()
	cloned.Mark("/b.go")

	if orig.Has("/b.go") {
		t.Error("original should not have /b.go")
	}
	if !cloned.Has("/a.go") {
		t.Error("clone should have /a.go from original")
	}
	if !cloned.Has("/b.go") {
		t.Error("clone should have /b.go")
	}
}

func TestSafeFindings_Clone(t *testing.T) {
	orig := NewSafeFindings()
	orig.Add(Finding{File: "a.go", Line: 1, Summary: "bug"})

	cloned := orig.Clone()
	cloned.Add(Finding{File: "b.go", Line: 2, Summary: "issue"})

	if orig.Len() != 1 {
		t.Errorf("original should have 1 finding, got %d", orig.Len())
	}
	if cloned.Len() != 2 {
		t.Errorf("clone should have 2 findings, got %d", cloned.Len())
	}
}

func TestSafeWritableRoots_Clone(t *testing.T) {
	orig := NewSafeWritableRoots("/tmp/a")

	cloned := orig.Clone()
	cloned.Add("/tmp/b")

	origList := orig.List()
	for _, r := range origList {
		if r == "/tmp/b" {
			t.Error("original should not have /tmp/b after clone mutation")
		}
	}
	cloneList := cloned.List()
	found := false
	for _, r := range cloneList {
		if r == "/tmp/b" {
			found = true
		}
	}
	if !found {
		t.Error("clone should have /tmp/b")
	}
}

func TestSafeScopedRules_Clone(t *testing.T) {
	orig := NewSafeScopedRules([]ScopedRule{
		{Path: "rules/a.md", Content: "rule a", Globs: []string{"*.go"}},
	})

	cloned := orig.Clone()

	// Mark a rule as attached on the clone.
	cloned.MatchAndAttach("/project/foo.go", "/project")

	// Original's attached set should be unaffected.
	result := orig.MatchAndAttach("/project/bar.go", "/project")
	if result == "" {
		t.Error("original should still be able to attach rules/a.md")
	}
}

func TestSafeAgentSwitch_Clone(t *testing.T) {
	orig := NewSafeAgentSwitch()
	orig.Request("plan")

	cloned := orig.Clone()

	// Take from clone should work.
	target, ok := cloned.Take()
	if !ok || target != "plan" {
		t.Errorf("clone Take() = %q, %v; want plan, true", target, ok)
	}

	// Original should still have the pending switch.
	target, ok = orig.Take()
	if !ok || target != "plan" {
		t.Errorf("original Take() = %q, %v; want plan, true", target, ok)
	}
}

func TestContext_ForSession(t *testing.T) {
	orig := Context{
		SessionID:              "ses_1",
		Directory:              "/tmp",
		Notepad:                NewSafeNotepad(),
		ReadFiles:              NewSafeReadFiles(),
		ReadImages:             NewSafeReadFiles(),
		DiscoveredInstructions: NewSafeReadFiles(),
		Findings:               NewSafeFindings(),
		WritableRoots:          NewSafeWritableRoots("/tmp"),
		ScopedRules:            NewSafeScopedRules(nil),
		AgentSwitch:            NewSafeAgentSwitch(),
	}
	orig.Notepad.Set("k", "v")

	cp := orig.ForSession()

	// Mutate the copy's notepad.
	cp.Notepad.Set("k", "changed")
	cp.Notepad.Set("new", "value")

	// Original should be unaffected.
	if v, _ := orig.Notepad.Get("k"); v != "v" {
		t.Errorf("original notepad k = %q, want v", v)
	}
	if _, ok := orig.Notepad.Get("new"); ok {
		t.Error("original notepad should not have key 'new'")
	}

	// Process-wide fields should be shared.
	if cp.SessionID != orig.SessionID {
		t.Error("SessionID should be shared")
	}
	if cp.Directory != orig.Directory {
		t.Error("Directory should be shared")
	}
}

func TestRegistry_Snapshot_SessionIsolation(t *testing.T) {
	notepad := NewSafeNotepad()
	notepad.Set("original", "value")

	reg := NewRegistry(&Context{
		Directory: t.TempDir(),
		Notepad:   notepad,
	})

	snap := reg.Snapshot()

	// Mutate the snapshot's notepad.
	snapCtx := snap.ToolContext()
	if snapCtx == nil {
		t.Fatal("snapshot ToolContext should not be nil")
	}
	snapCtx.Notepad.Set("original", "modified")
	snapCtx.Notepad.Set("added", "new")

	// Original should be unaffected.
	origCtx := reg.ToolContext()
	if v, _ := origCtx.Notepad.Get("original"); v != "value" {
		t.Errorf("original notepad = %q, want 'value'", v)
	}
	if _, ok := origCtx.Notepad.Get("added"); ok {
		t.Error("original should not have 'added' key")
	}
}
