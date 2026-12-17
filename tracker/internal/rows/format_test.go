package rows

import (
	"reflect"
	"strings"
	"testing"
)

// Other programs read the stored files, so these names and types are a
// promise (see "Stored files" in README.md). Adding a field is fine: list it
// here too. Renaming, removing or retyping one needs a new SchemaVersion.
var (
	identityFormat = map[string]string{
		"user_key": "string", "user_email": "string", "account_uuid": "string",
		"organization_id": "string", "plan": "string", "seat_type": "string",
		"session_id": "string",
	}
	metricFormat = map[string]string{
		"schema_version": "int", "dedupe_key": "string", "name": "string",
		"value": "float64", "temporality": "string", "start_time": "time.Time",
		"time": "time.Time", "received_at": "time.Time", "time_suspect": "bool",
		"attributes": "map[string]string", "resource": "map[string]string",
	}
	eventFormat = map[string]string{
		"schema_version": "int", "dedupe_key": "string", "name": "string",
		"time": "time.Time", "received_at": "time.Time", "time_suspect": "bool",
		"sequence": "int64", "input_tokens": "int64", "output_tokens": "int64",
		"cache_read_tokens": "int64", "cache_creation_tokens": "int64",
		"cache_creation_1h_tokens": "int64", "cache_creation_5m_tokens": "int64",
		"context_window_size": "int64", "cost_micros": "int64", "duration_ms": "int64",
		"ttft_ms": "int64", "tool_input_bytes": "int64", "tool_result_bytes": "int64",
		"prompt_length": "int64", "response_length": "int64", "status_code": "int64",
		"attempt": "int64", "attributes": "map[string]string", "resource": "map[string]string",
	}
	secretFormat = map[string]string{
		"schema_version": "int", "dedupe_key": "string", "name": "string",
		"time": "time.Time", "received_at": "time.Time", "user_key": "string",
		"session_id": "string", "kind": "string",
	}
)

func TestStoredFormatIsStable(t *testing.T) {
	if SchemaVersion != 1 {
		t.Fatalf("SchemaVersion = %d: update the formats in this test and README.md, and tell whoever reads the files", SchemaVersion)
	}
	tests := []struct {
		name string
		row  any
		want []map[string]string
	}{
		{"metric", Metric{}, []map[string]string{metricFormat, identityFormat}},
		{"event", Event{}, []map[string]string{eventFormat, identityFormat}},
		{"secret_blocked", SecretBlocked{}, []map[string]string{secretFormat}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := jsonFields(reflect.TypeOf(tt.row))
			listed := map[string]bool{}
			for _, format := range tt.want {
				for name, typ := range format {
					listed[name] = true
					if got[name] != typ {
						t.Errorf("field %q has type %q, want %q: this breaks readers of schema_version 1", name, got[name], typ)
					}
				}
			}
			for name := range got {
				if !listed[name] {
					t.Errorf("new field %q: add it to this test and, if readers need it, to README.md", name)
				}
			}
		})
	}
}

// jsonFields returns the type of each JSON field of struct type t, including
// those of embedded structs.
func jsonFields(t reflect.Type) map[string]string {
	out := map[string]string{}
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			for name, typ := range jsonFields(f.Type) {
				out[name] = typ
			}
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		out[name] = f.Type.String()
	}
	return out
}
