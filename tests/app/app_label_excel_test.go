package app_test

import (
	"testing"

	. "cctools/internal/app"
)

// Saving the file asks where to put it, which needs a window; what is refused
// before that is what can be tried here. The contents are tried in the store.
func TestTheChosenLabelDataIsOpenToStaff(t *testing.T) {
	a := adminApp(t)
	SetAdminForTest(a, false) // new tool and tool list do not ask for the password
	_, picture := redPNG(t)
	codeless, err := a.AddCodelessTool("チョーク", 1, picture)
	if err != nil {
		t.Fatal(err)
	}

	for name, codes := range map[string][]string{"nothing chosen": nil, "codeless": codeless} {
		if _, err := a.ExportCodeExcelOf(codes); err == nil || err == ErrNotAdminForTest {
			t.Errorf("%s: %v", name, err)
		}
	}

	SetUnlockedForTest(a, false) // before the password of the start
	if _, err := a.ExportCodeExcelOf(codeless); err == nil {
		t.Error("the locked app answered")
	}
}
