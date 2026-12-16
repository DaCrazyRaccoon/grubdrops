package store

// Streaks over drops per account: default follows the global setting, on
// and off override it.
const (
	StreaksDefault = "default"
	StreaksOn      = "on"
	StreaksOff     = "off"
)

// ValidStreaksMode reports whether m is a per-account Streaks over drops mode.
func ValidStreaksMode(m string) bool {
	return m == StreaksDefault || m == StreaksOn || m == StreaksOff
}

// StreaksOverDrops reports whether an account with mode m has Streaks over
// drops on, given the global setting. An unknown mode follows the global.
func StreaksOverDrops(m string, global bool) bool {
	switch m {
	case StreaksOn:
		return true
	case StreaksOff:
		return false
	}
	return global
}
