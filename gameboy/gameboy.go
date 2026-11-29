package gameboy

type Ram [1 << 16]uint8

type GameBoy struct {
	RAM                  Ram
	Reg                  CPURegisters
	Started              bool
	IMEEnablePending     bool
	InvalidOpcodeReached bool
	Timer                Timer
}

func (gb GameBoy) TickMCycle() {
	gb.Timer.tickMCycle()
}

func (gb GameBoy) ReadByAddress(addr uint16) byte {
	return gb.RAM[addr]
}

func (gb *GameBoy) WriteOnAddress(value uint8, addr uint16) {
	gb.RAM[addr] = value
}

// WriteInterruptEnable writes into the IE/Interrupt enable register, present
// in the address 0xFFFF in RAM.
func (gb *GameBoy) WriteInterruptEnable(value uint8) {
	gb.RAM[0xFFFF] = value
}

// ReadInterruptEnable reads the IE/Interrupt enable register, present
// in the address 0xFFFF in RAM.
func (gb *GameBoy) ReadInterruptEnable() uint8 {
	return gb.RAM[0xFFFF]
}

// WriteInterruptFlag writes into the IF/Interrupt flag register, present in the
// address 0xFF0F in RAM.
func (gb *GameBoy) WriteInterruptFlag(value uint8) {
	gb.RAM[0xFF0F] = value
}

// ReadInterruptFlag reads the IF/Interrupt flag register, present in the
// address 0xFF0F in RAM.
func (gb *GameBoy) ReadInterruptFlag() uint8 {
	return gb.RAM[0xFF0F]
}

func (gb *GameBoy) ResetVBlankInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11111110)
}

func (gb *GameBoy) ResetLCDInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11111101)
}

func (gb *GameBoy) ResetTimerInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11111011)
}

func (gb *GameBoy) ResetSerialInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11110111)
}

func (gb *GameBoy) ResetJoypadInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11101111)
}

// FetchCycle returns the opcode contained in the provided address and whether an interrupt must be handled.
func (gb *GameBoy) FetchCycle(addr uint16) (uint8, bool) {
	// The relevant bits in IR and IE are the 5 lowest bits, that is, 0th to 4th.
	// IE controls whether a specific interrupt handler may be called.
	// IF controls whether a specific interrupt handler is being requested.
	pending := gb.ReadInterruptEnable() & gb.ReadInterruptFlag() & 0x1F

	// An interrupt must be dealt with if they are enabled (IME = true) and pending is not null, i.e.,
	// a specific interrupt has been requested and is allowed to be called
	interrupt := gb.Reg.IME && (pending != 0)

	return gb.ReadByAddress(addr), interrupt
}

func NewGameBoy() GameBoy {
	return GameBoy{}
}
