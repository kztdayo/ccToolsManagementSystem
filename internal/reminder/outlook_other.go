//go:build !windows

package reminder

import "errors"

// Outlook is only there on Windows.
type Outlook struct{}

var errNoOutlook = errors.New("Outlookでの送信はWindowsだけです")

func (Outlook) Ready() error           { return errNoOutlook }
func (Outlook) Open() (Session, error) { return nil, errNoOutlook }
