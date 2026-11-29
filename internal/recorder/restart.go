package recorder

import "time"

// healthyLongEnough only clears the restart counter after a capture has
// stayed up for a meaningful interval, not merely emitted its first frame.
func healthyLongEnough(last, now time.Time) bool {
	return !last.IsZero() && now.Sub(last) >= 30*time.Second
}
