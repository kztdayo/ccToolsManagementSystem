package auth_test

import (
	"testing"

	. "cctools/internal/auth"
)

func TestValidPIN(t *testing.T) {
	for pin, want := range map[string]bool{"0000": true, "9876": true, "123": false, "12345": false, "12a4": false, "": false} {
		if ValidPIN(pin) != want {
			t.Errorf("ValidPIN(%q) != %v", pin, want)
		}
	}
}

func TestHashAndVerify(t *testing.T) {
	a, err := HashPIN("1234")
	b, err2 := HashPIN("1234")
	if err != nil || err2 != nil || a == b {
		t.Fatal("hashes must be salted", err, err2)
	}
	if !VerifyPIN("1234", a) || VerifyPIN("1235", a) || VerifyPIN("1234", "") || VerifyPIN("1234", "x$y$z$w") {
		t.Fatal("verify is wrong")
	}
}
