package cmd

import (
	"errors"
	"testing"

	"github.com/clevyr/kubedb/internal/finalizer"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecute_finalizerError(t *testing.T) {
	errRun := errors.New("run failed")

	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{"success", func() error { return nil }, nil},
		{"error", func() error { return errRun }, errRun},
		{"panic", func() error { panic("oh no") }, errPanic},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previous := finalizer.Default
			finalizer.Default = &finalizer.Finalizers{}
			t.Cleanup(func() { finalizer.Default = previous })

			var called bool
			var got error
			finalizer.Add(func(err error) {
				called = true
				got = err
			})

			cmd := &cobra.Command{
				RunE:          func(_ *cobra.Command, _ []string) error { return tt.run() },
				SilenceErrors: true,
				SilenceUsage:  true,
			}
			cmd.SetArgs([]string{})

			require.ErrorIs(t, Execute(cmd), tt.want)
			assert.True(t, called)
			require.ErrorIs(t, got, tt.want)
		})
	}
}
