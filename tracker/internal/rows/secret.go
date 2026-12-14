package rows

import "time"

// SecretBlockedEvent is the Name of every SecretBlocked row.
const SecretBlockedEvent = "secret_blocked"

// SecretBlocked records that the key-guard hook stopped a prompt holding a
// key. It never holds the key or the prompt.
type SecretBlocked struct {
	SchemaVersion int       `json:"schema_version"`
	DedupeKey     string    `json:"dedupe_key"`
	Name          string    `json:"name"`
	Time          time.Time `json:"time"`
	ReceivedAt    time.Time `json:"received_at"`
	// UserKey is who the session belongs to, if the tracker has already
	// seen telemetry from it; otherwise "unknown" and the report matches
	// it up later by SessionID.
	UserKey   string `json:"user_key"`
	SessionID string `json:"session_id,omitempty"`
	// Kind is the kind of key, such as "aws" or "private_key".
	Kind string `json:"kind"`
}

// NewSecretBlocked returns the row for one blocked prompt. An empty userKey
// becomes "unknown".
func NewSecretBlocked(sessionID, kind, userKey string, at time.Time) SecretBlocked {
	if userKey == "" {
		userKey = unknownUser
	}
	row := SecretBlocked{
		SchemaVersion: SchemaVersion,
		Name:          SecretBlockedEvent,
		Time:          at,
		ReceivedAt:    at,
		UserKey:       userKey,
		SessionID:     sessionID,
		Kind:          kind,
	}
	var b keyBuilder
	b.add("kind", SecretBlockedEvent)
	b.addTime("time", at)
	b.add("session", sessionID)
	b.add("secret", kind)
	row.DedupeKey = b.sum()
	return row
}
