package rtc

// Test-only views of MediaKeyController's single flight. This file is compiled only into this
// package's tests, so the tests can wait for a read to settle instead of sleeping.

var closedMediaKeyFlightDone = func() chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}()

// MediaKeyReadInFlight reports whether a media-key read is in flight. A trigger starts its flight
// synchronously, so a false result right after a call means that call started no read.
func MediaKeyReadInFlight(c *MediaKeyController) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.inflight != nil
}

// MediaKeyFlightDone returns a channel that is closed once the most recently started read has
// settled completely (its installs, bookkeeping, follow-up scheduling and failure report have all
// run), or a closed channel before any read has started.
func MediaKeyFlightDone(c *MediaKeyController) <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inflight != nil {
		return c.inflight.done
	}
	if c.lastFlight != nil {
		return c.lastFlight.done
	}
	return closedMediaKeyFlightDone
}
