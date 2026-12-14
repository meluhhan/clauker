package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNotifyPostsText(t *testing.T) {
	var got map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			t.Errorf("got %s with Content-Type %q", r.Method, r.Header.Get("Content-Type"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	w, err := NewWebhook(srv.URL + "/hook?key=abc")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Notify(context.Background(), "hello"); err != nil {
		t.Fatal(err)
	}
	if got["text"] != "hello" || len(got) != 1 {
		t.Fatalf("body = %v, want {text: hello}", got)
	}
}

func TestNotifyReportsBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	w, err := NewWebhook(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Notify(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v, want a 403 error", err)
	}
}

func TestNotifyErrorHidesURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL + "/hook?key=TOPSECRET"
	srv.Close() // nothing listens any more

	w, err := NewWebhook(url)
	if err != nil {
		t.Fatal(err)
	}
	err = w.Notify(context.Background(), "x")
	if err == nil {
		t.Fatal("want an error from a closed server")
	}
	if strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("error leaks the webhook URL: %v", err)
	}
}

func TestNewWebhookRejectsUnsafeURLs(t *testing.T) {
	for _, u := range []string{"", "not a url", "http://chat.example.com/hook", "ftp://example.com/x", "https://"} {
		if _, err := NewWebhook(u); err == nil {
			t.Errorf("NewWebhook(%q) succeeded, want an error", u)
		}
	}
	for _, u := range []string{"https://chat.googleapis.com/v1/spaces/x/messages?key=k", "http://127.0.0.1:9/hook"} {
		if _, err := NewWebhook(u); err != nil {
			t.Errorf("NewWebhook(%q) = %v, want ok", u, err)
		}
	}
}
