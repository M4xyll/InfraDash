package integrations

// Test hooks for the external test package (integrations_test).

// WaitIdle blocks until no sync is running.
func (m *Module) WaitIdle() { m.flights.waitIdle() }

// SyncWaiters returns the number of callers waiting on the running sync of
// an integration, or -1 when none is running.
func (m *Module) SyncWaiters(id string) int { return m.flights.waitersOf(id) }
