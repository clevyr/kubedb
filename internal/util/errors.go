package util

import "errors"

var (
	ErrNoDump        = errors.New("database does not support dump")
	ErrNoDumpFilter  = errors.New("database does not support dump flag")
	ErrNoExec        = errors.New("database does not support exec")
	ErrNoPortForward = errors.New("database does not support port forwarding")
	ErrNoRestore     = errors.New("database does not support restore")
)
