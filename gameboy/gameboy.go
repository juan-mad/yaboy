package gameboy

import "bytes"

type Ram [1 << 16]uint8

const DIVRegister uint16 = 0xFF04
const TIMARegister uint16 = 0xFF05
const TMARegister uint16 = 0xFF06
const TACRegister uint16 = 0xFF07

type TIMAOverflowState int8

const (
	Running TIMAOverflowState = iota
	StageA
	StageB
)

type GameBoy struct {
	RAM                  Ram
	Reg                  CPURegisters
	Started              bool
	IMEEnablePending     bool
	InvalidOpcodeReached bool
	Timer                Timer
	WritingTIMA          bool
	StateTIMA            TIMAOverflowState
	previousTIMASignal   bool
	TestBuffer           *bytes.Buffer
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

func (gb GameBoy) ReadByAddress(addr uint16) byte {
	switch addr {
	case TIMARegister:
		// because I do M cycle tick after CPU steps, this should happen
		if gb.StateTIMA == StageB {
			return gb.RAM[TMARegister]
		}
	case TACRegister:
		// All but 0-2 bits should always read 1
		return gb.RAM[TACRegister] | 0xF8
	}
	return gb.RAM[addr]
}

// WriteOnAddress writes a byte value in the specified address.
// Wiring in 0xFF04 (DIV register) always resets the system clock and thus DIV
// to 0.
// We flag it if we are writing on TIMA, as it could cancel out an overflow cycle
func (gb *GameBoy) WriteOnAddress(value uint8, addr uint16) {
	switch addr {
	case DIVRegister:
		gb.RAM[addr] = 0
		gb.Timer.systemClock = 0
		gb.HandleTIMARegister()
		return
	case TIMARegister:
		gb.WritingTIMA = true
		gb.RAM[addr] = value
	case TACRegister:
		gb.RAM[addr] = value & 0x07
	default:
		gb.RAM[addr] = value
	}

	if addr == 0xFF02 && value == 0x81 {
		gb.TestBuffer.WriteByte(gb.RAM[0xFF01])
	}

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

// ResetVBlankInterruptFlag sets the VBlank interrupt flag back to 0
func (gb *GameBoy) ResetVBlankInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11111110)
}

// SetVBlankInterruptFlag sets the VBlank interrupt flag to 1
func (gb *GameBoy) SetVBlankInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() | 0b00000001)
}

// ResetLCDInterruptFlag sets the LCD interrupt flag back to 0
func (gb *GameBoy) ResetLCDInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11111101)
}

// SetLCDInterruptFlag sets the LCD interrupt flag to 1
func (gb *GameBoy) SetLCDInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() | 0b00000010)
}

// ResetTimerInterruptFlag sets the Timer interrupt flag back to 0
func (gb *GameBoy) ResetTimerInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11111011)
}

// SetTimerInterruptFlag sets the Timer interrupt flag to 1
func (gb *GameBoy) SetTimerInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() | 0b00000100)
}

// ResetSerialInterruptFlag sets the Serial interrupt flag back to 0
func (gb *GameBoy) ResetSerialInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11110111)
}

// SetSerialInterruptFlag sets the Serial interrupt flag back to 0
func (gb *GameBoy) SetSerialInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() | 0b00001000)
}

// ResetJoypadInterruptFlag sets the Joypad interrupt flag back to 0
func (gb *GameBoy) ResetJoypadInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() & 0b11101111)
}

// SetJoypadInterruptFlag sets the Joypad interrupt flag back to 0
func (gb *GameBoy) SetJoypadInterruptFlag() {
	gb.WriteInterruptFlag(gb.ReadInterruptFlag() | 0b00010000)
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
