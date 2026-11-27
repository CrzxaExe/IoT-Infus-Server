package constants

// Common notification levels used by devices.
// Other values are still accepted so devices can introduce new levels.
const (
	NOTIFY_LEVEL_LOW     string = "low"
	NOTIFY_LEVEL_MID     string = "mid"
	NOTIFY_LEVEL_WARNING string = "warning"
	NOTIFY_LEVEL_CRITICAL string = "critical"
)

// NOTIFY_LEVELS is the list of known notification levels.
var NOTIFY_LEVELS = map[string]bool{
	NOTIFY_LEVEL_LOW:      true,
	NOTIFY_LEVEL_MID:      true,
	NOTIFY_LEVEL_WARNING:  true,
	NOTIFY_LEVEL_CRITICAL: true,
}
