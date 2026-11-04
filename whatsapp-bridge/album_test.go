package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAlbumRejectsWholeBatchBeforeSending(t *testing.T) {
	const token = "album-test-token-0123456789abcdef"
	root := t.TempDir()
	image := filepath.Join(root, "card.jpg")
	if err := os.WriteFile(image, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.jpg")
	if err := os.WriteFile(outside, []byte("private"), 0600); err != nil {
		t.Fatal(err)
	}
	document := filepath.Join(root, "document.pdf")
	if err := os.WriteFile(document, []byte("pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	mux := newRESTMux(newTestClient(&mockLIDStore{}), newTestMessageStore(t), 8080, token, []string{root})
	for _, test := range []struct {
		name   string
		paths  []string
		status int
	}{
		{"one outside file rejects the batch", []string{image, outside}, http.StatusForbidden},
		{"document in images rejected", []string{image, document}, http.StatusBadRequest},
		{"one image uses single send", []string{image}, http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, _ := json.Marshal(SendMessageRequest{Recipient: "123@g.us", MediaPaths: test.paths})
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/api/send", strings.NewReader(string(body)))
			req.Header.Set("Authorization", "Bearer "+token)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("status %d, want %d: %s", response.Code, test.status, response.Body.String())
			}
		})
	}
}
