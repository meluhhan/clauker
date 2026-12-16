package rows

import (
	"encoding/json"
	"time"
)

// WorkReport is one laptop's report of its person's own git activity
// (commits, lines and pull requests by day), as the receiver checked it.
// Each report replaces the earlier ones: readers keep the latest per person.
type WorkReport struct {
	SchemaVersion int             `json:"schema_version"`
	ReceivedAt    time.Time       `json:"received_at"`
	UserKey       string          `json:"user_key"` // the person's email, lower-case
	Work          json.RawMessage `json:"work"`
}
