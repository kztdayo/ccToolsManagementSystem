package app_test

import (
	"testing"
	"time"

	. "cctools/internal/app"
	"cctools/internal/due"
)

func TestTheLendingScreenIsToldWhenToReturn(t *testing.T) {
	a := adminApp(t)
	SetAdminForTest(a, false) // anyone at the lending screen sees it

	got, err := a.ReturnBy()
	if err != nil {
		t.Fatal(err)
	}
	day, err := time.ParseInLocation(due.DateKey, got, time.Local)
	if err != nil || !day.After(time.Now()) {
		t.Errorf("return by %q, %v", got, err)
	}

	SetUnlockedForTest(a, false) // before the password of the start
	if _, err := a.ReturnBy(); err == nil {
		t.Error("the locked app answered")
	}
}
