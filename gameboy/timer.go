package gameboy

type Timer struct {
	counter uint64
}

func (t Timer) tickMCycle() {
	t.counter = t.counter + 4
}
