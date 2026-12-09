package gameboy

type Timer struct {
	systemClock uint64
}

// Adds to the internal clock the equivalent of an MCycle, that is, 4 TCycles
func (t *Timer) tickMCycle() {
	t.systemClock = t.systemClock + 4
}
