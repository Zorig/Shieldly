package worker

import "time"

func backoffDuration(attempts int32, base, max time.Duration) time.Duration {
	if base <= 0 {
		base = 1 * time.Second
	}
	if max <= 0 {
		max = 2 * time.Minute
	}
	if attempts <= 1 {
		return base
	}

	delay := time.Duration(attempts*attempts) * base
	if delay > max {
		return max
	}
	return delay
}
