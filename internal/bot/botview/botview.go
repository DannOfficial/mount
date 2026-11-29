package botview

import "time"

type LogEntry struct {
	Time     time.Time
	Level    string
	Category string
	Message  string
}

type UserRow struct {
	JID      string
	LastSeen time.Time
	Active   bool
	Store    string
}

type ManagerStatus struct {
	Enabled      bool
	Running      bool
	StartedAt    time.Time
	LastAction   string
	LastActionAt time.Time
	LastError    string
}
