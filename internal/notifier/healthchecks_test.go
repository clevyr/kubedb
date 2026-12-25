package notifier

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/clevyr/kubedb/internal/log/mask"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthchecks_Finished(t *testing.T) {
	previous := mask.Default
	mask.Default = &mask.Masker{}
	t.Cleanup(func() { mask.Default = previous })
	mask.Add("hunter2")

	tests := []struct {
		name     string
		err      error
		wantPath string
		wantBody string
	}{
		{"success", nil, "/uuid", "summary"},
		{"failure", errors.New("auth failed: hunter2"), "/uuid/fail", "Error: auth failed: ***\n\nsummary"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var path, body string
			server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				path, body = r.URL.Path, string(b)
			}))

			h := &Healthchecks{url: server.URL + "/uuid", log: "summary"}
			err := h.Finished(t.Context(), tt.err)
			server.Close()

			require.NoError(t, err)
			assert.Equal(t, tt.wantPath, path)
			assert.Equal(t, tt.wantBody, body)
		})
	}
}
