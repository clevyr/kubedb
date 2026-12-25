package mask

import (
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"sync"
)

//nolint:gochecknoglobals
var Default = &Masker{}

type Masker struct {
	masks []string
	mu    sync.RWMutex
}

func (m *Masker) Add(masks ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range masks {
		// Exec errors can contain the request URL, where the shell-quoted command is query-escaped
		quoted := strings.ReplaceAll(v, "'", `'"'"'`)
		for _, variant := range []string{v, quoted, url.QueryEscape(v), url.QueryEscape(quoted)} {
			if !slices.Contains(m.masks, variant) {
				m.masks = append(m.masks, variant)
			}
		}
	}
}

func Add(masks ...string) {
	Default.Add(masks...)
}

func (m *Masker) MaskAttr(_ []string, attr slog.Attr) slog.Attr {
	var newVal string
	var changed bool
	switch val := attr.Value.Any().(type) {
	case string:
		newVal, changed = m.replace(val)
	case fmt.Stringer:
		newVal, changed = m.replace(val.String())
	}
	if changed {
		return slog.String(attr.Key, newVal)
	}
	return attr
}

func MaskAttr(groups []string, attr slog.Attr) slog.Attr { //nolint:revive
	return Default.MaskAttr(groups, attr)
}

// String returns str with any masked values replaced.
func (m *Masker) String(str string) string {
	str, _ = m.replace(str)
	return str
}

func String(str string) string {
	return Default.String(str)
}

func (m *Masker) replace(str string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var changed bool
	for _, password := range m.masks {
		if strings.Contains(str, password) {
			changed = true
			str = strings.ReplaceAll(str, password, "***")
		}
	}
	return str, changed
}
