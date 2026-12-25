// Package reminder writes and sends the mail that asks for overdue tools back.
package reminder

import (
	"regexp"
	"strings"
)

// Students have an address made of their number.
const domain = "ge.osaka-sandai.ac.jp"

var studentNo = regexp.MustCompile(`^[0-9a-z]+$`)

// Address gives the school address of a student number. It refuses anything
// but letters and digits, so that nothing else can get into a mail header.
func Address(no string) (string, bool) {
	no = strings.ToLower(strings.TrimSpace(no))
	if !studentNo.MatchString(no) {
		return "", false
	}
	return no + "@" + domain, true
}
