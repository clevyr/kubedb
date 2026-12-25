package storage

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"

	"cloud.google.com/go/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsGCS(t *testing.T) {
	type args struct {
		path string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{"relative local", args{"test.sql"}, false},
		{"absolute local", args{"/home/test/test.sql"}, false},
		{"gcs bucket", args{"gs://test"}, true},
		{"gcs bucket file", args{"gs://test/test.sql"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsGCS(tt.args.path))
		})
	}
}

func TestIsGCSDir(t *testing.T) {
	type args struct {
		path string
	}
	tests := []struct {
		name string
		args args
		want bool
	}{
		{"relative local", args{"test.sql"}, false},
		{"absolute local", args{"/home/test/test.sql"}, false},
		{"gcs bucket", args{"gs://test"}, true},
		{"gcs bucket file", args{"gs://test/test.sql"}, false},
		{"gcs bucket dir", args{"gs://test/subdir/"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsGCSDir(tt.args.path))
		})
	}
}

func TestGCS_PutObject(t *testing.T) {
	errRead := errors.New("read failed")

	tests := []struct {
		name    string
		r       io.Reader
		wantErr error
		want    int32
	}{
		{"finalizes the object", strings.NewReader("data"), nil, 1},
		{"aborts on read error", io.MultiReader(strings.NewReader("data"), iotest.ErrReader(errRead)), errRead, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var uploads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, err := io.ReadAll(r.Body)
				if err != nil {
					return
				}
				if assert.Contains(t, string(body), "data") {
					uploads.Add(1)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"bucket":"bucket","name":"dump.sql"}`)
			}))
			t.Setenv("STORAGE_EMULATOR_HOST", server.URL)

			client, err := NewGCS(t.Context(), storage.ScopeReadWrite, "")
			require.NoError(t, err)

			err = client.PutObject(t.Context(), tt.r, "gs://bucket/dump.sql")
			require.ErrorIs(t, err, tt.wantErr)

			// Wait for pending requests before checking
			server.Close()
			assert.Equal(t, tt.want, uploads.Load())
		})
	}
}
