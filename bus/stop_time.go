// Package bus resolves boarding and arrival times within a shuttle trip.
package bus

// StopTime is a known clock time or a bounded estimate on the service day.
type StopTime struct {
	Minutes   int // Minutes since midnight.
	Estimated bool
}

// TimeAt reads one trip in stop order, with nil for each unpublished time.
// As in Server's bus.stop-time-estimate-bounds rule, a gap uses the midpoint
// of its nearest published bounds, rounded up to the next whole minute.
// The result is unknown if the bounds are missing, invalid or cross midnight.
func TimeAt(minutes []*int, index int) (StopTime, bool) {
	if index < 0 || index >= len(minutes) {
		return StopTime{}, false
	}
	left, right := index, index
	for left >= 0 && minutes[left] == nil {
		left--
	}
	for right < len(minutes) && minutes[right] == nil {
		right++
	}
	if left < 0 || right >= len(minutes) {
		return StopTime{}, false
	}
	start, end := *minutes[left], *minutes[right]
	if start < 0 || end >= 24*60 || start > end {
		return StopTime{}, false
	}
	return StopTime{Minutes: (start + end + 1) / 2, Estimated: left != right}, true
}
