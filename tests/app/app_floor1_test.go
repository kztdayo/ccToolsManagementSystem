package app_test

import (
	"slices"
	"strings"
	"testing"

	. "cctools/internal/app"
	"cctools/internal/store"
)

func TestTheMachiningFloorToolsAreImportedOnce(t *testing.T) {
	a := adminApp(t)
	SetAdminForTest(a, false) // the tool list does not ask for the password

	pending, err := a.Floor1Pending()
	if err != nil || pending != 18 {
		t.Fatalf("pending = %d, %v", pending, err)
	}
	added, err := a.ImportFloor1()
	if err != nil || added != 18 {
		t.Fatalf("added = %d, %v", added, err)
	}

	tools, err := a.Tools()
	if err != nil || len(tools) != 18 {
		t.Fatalf("tools = %d, %v", len(tools), err)
	}
	shelves := []string{"A-1", "A-2", "B-1", "B-2", "C-1", "C-2"}
	for _, tool := range tools {
		d := tool.Details
		if !slices.Contains(shelves, d.Shelf) || d.Tier < 1 || d.Tag == "" || d.Category == "" ||
			d.Code == "" || d.RegNo == "" || tool.Location == "" {
			t.Errorf("%s: %q %+v", tool.Name, tool.Location, d)
		}
		// The states shown in the sample page are not real ones.
		if tool.Total != 1 || tool.Available != 1 {
			t.Errorf("%s: %d of %d in stock", tool.Name, tool.Available, tool.Total)
		}
	}

	// Yellow means "projects and thesis students only" since the production list;
	// what needs the safety course is lent to anyone who took it.
	course := map[string]bool{"充電式インパクトドライバ": true, "充電式ドライバドリル": true,
		"ジグソー": true, "ステップドリル・金工錐セット": true}
	for _, tool := range tools {
		d := tool.Details
		if d.Tag == store.TagLimited {
			t.Errorf("%s is marked as for projects only", tool.Name)
		}
		if course[tool.Name] {
			delete(course, tool.Name)
			if d.Tag != store.TagFree || !strings.Contains(d.Note, "安全講習") {
				t.Errorf("%s: class %q, note %q", tool.Name, d.Tag, d.Note)
			}
		}
	}
	if len(course) != 0 {
		t.Errorf("not imported: %v", course)
	}

	if pending, err = a.Floor1Pending(); err != nil || pending != 0 {
		t.Errorf("pending after import = %d, %v", pending, err)
	}
	if added, err = a.ImportFloor1(); err != nil || added != 0 {
		t.Errorf("imported again: %d, %v", added, err)
	}
}
