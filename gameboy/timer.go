package gameboy

type Timer struct {
	systemClock uint64
}

// Adds to the internal clock the equivalent of an MCycle, that is, 4 TCycles
func (t *Timer) tickMCycle() {
	t.systemClock = t.systemClock + 4
}

// Returns the AND gate of TAC Enable and the selected bit of the
// DIV/system clock register, to be watched for falling edges
func (gb *GameBoy) GetTACDIVSignal() bool {
	// TAC Enable bit is the 2nd bit of the TAC register
	TAC := gb.ReadByAddress(TACRegister)
	TACEnable := (TAC>>2)&0b1 != 0

	// Value of the 0th and 1st bits of the TAC register select
	// a specific bit of our system clock
	// 0x00 -> 9th bit
	// 0x01 -> 3rd bit
	// 0x10 -> 5th biy
	// 0x11 -> 7th bit
	selectedBit := [4]uint{9, 3, 5, 7}[TAC&3]
	bitValue := (uint16(gb.Timer.systemClock)>>selectedBit)&1 != 0

	// Return the AND gate of these two values
	return bitValue && TACEnable
}

// UpdateTimerDividerRegisters checks and modifies timer and divider registers
// when the internal clock reaches specific values
// Lots of edge cases, so commenting everything
func (gb *GameBoy) HandleTIMARegister() {
	// Get current signal (AND gate of selected bit and TAC enable)
	currentSignal := gb.GetTACDIVSignal()

	fallingEdge := !currentSignal && gb.previousTIMASignal

	gb.previousTIMASignal = currentSignal

	// Continue with this logic if we are in running stage, not writing to TIMA,
	// and there is a falling edge
	if !fallingEdge || gb.WritingTIMA || gb.StateTIMA != Running {
		return
	}

	gb.RAM[TIMARegister]++
	if gb.RAM[TIMARegister] == 0x00 {
		gb.StateTIMA = StageA
	}
}

// TickMCycle is the GameBoy function that makes the system clock increase
// by 1 M Cycle. Since the DIV register consists of the 15th to 8th bits of the
// system clock, we update it here.
func (gb *GameBoy) TickMCycle() {
	// TIMER AND DIVIDER REGISTER LOGIC
	// Increase system clock
	gb.Timer.tickMCycle()
	gb.RAM[DIVRegister] = uint8(gb.Timer.systemClock >> 8)
	gb.HandleTIMARegister()

	// Update TIMA register update stage state
	switch gb.StateTIMA {
	case StageB: // if last Mcycle was stage B, back to normal
		gb.RAM[TIMARegister] = gb.RAM[TMARegister]
		gb.SetTimerInterruptFlag()
		gb.StateTIMA = Running
	case StageA: // if last Mcycle was stage A, we go to stage B
		gb.StateTIMA = StageB
	}

	gb.WritingTIMA = false
}
