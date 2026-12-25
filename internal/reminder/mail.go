package reminder

// Message is one reminder as it goes out.
type Message struct{ To, Subject, Body string }

// MailApp is the program on this PC that sends mail.
type MailApp interface {
	// Ready says why it cannot send, or nil. It starts nothing.
	Ready() error
	// Open gets a session. Use and close it on the goroutine that opened it.
	Open() (Session, error)
}

// Session sends mails one by one.
type Session interface {
	Send(Message) error
	Close()
}
