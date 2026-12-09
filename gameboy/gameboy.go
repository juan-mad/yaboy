package gameboy

import "bytes"

type Ram [1 << 16]uint8

const JOYPRegister uint16 = 0xFF00
const SBRegister uint16 = 0xFF01
const SCRegister uint16 = 0xFF02
const DIVRegister uint16 = 0xFF04
const TIMARegister uint16 = 0xFF05
const TMARegister uint16 = 0xFF06
const TACRegister uint16 = 0xFF07
const IFRegister uint16 = 0xFF0F
const AUD1SWEEPRegister uint16 = 0xFF10
const AUD1LENRegister uint16 = 0xFF11
const AUD1ENVRegister uint16 = 0xFF12
const AUD1LOWRegister uint16 = 0xFF13
const AUD1HIGHRegister uint16 = 0xFF14
const AUD2LENRegister uint16 = 0xFF16
const AUD2ENVRegister uint16 = 0xFF17
const AUD2LOWRegister uint16 = 0xFF18
const AUD2HIGHRegister uint16 = 0xFF19
const AUD3ENARegister uint16 = 0xFF1A
const AUD3LENRegister uint16 = 0xFF1B
const AUD3LEVELRegister uint16 = 0xFF1C
const AUD3LOWRegister uint16 = 0xFF1D
const AUD3HIGHRegister uint16 = 0xFF1E
const AUD4LENRegister uint16 = 0xFF20
const AUD4ENVRegister uint16 = 0xFF21
const AUD4POLYRegister uint16 = 0xFF22
const AUD4GORegister uint16 = 0xFF23
const AUDVOLRegister uint16 = 0xFF24
const AUDTERMRegister uint16 = 0xFF25
const AUDENARegister uint16 = 0xFF26
const LCDCRegister uint16 = 0xFF40
const STATRegister uint16 = 0xFF41
const SCYRegister uint16 = 0xFF42
const SCXRegister uint16 = 0xFF43
const LYRegister uint16 = 0xFF44
const LYCRegister uint16 = 0xFF45
const DMARegister uint16 = 0xFF46
const BGPRegister uint16 = 0xFF47
const OBP0Register uint16 = 0xFF48
const OBP1Register uint16 = 0xFF49
const WYRegister uint16 = 0xFF4A
const WXRegister uint16 = 0xFF4B
const IERegister uint16 = 0xFFFF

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
	// mimick initial state of DMG after boot rom

	gb := GameBoy{}

	gb.Reg.WriteA(0x01)
	gb.Reg.SetZeroFlag(true)
	gb.Reg.SetSubstractionFlag(false)
	// TODO
	gb.Reg.SetHalfCarryFlag(false)
	gb.Reg.SetCarryFlag(false)
	//

	gb.Reg.WriteB(0x00)
	gb.Reg.WriteC(0x13)
	gb.Reg.WriteD(0x00)
	gb.Reg.WriteE(0xD8)
	gb.Reg.WriteH(0x01)
	gb.Reg.WriteL(0x4D)
	gb.Reg.WritePC(0x0100)
	gb.Reg.WriteSP(0xFFFE)

	gb.RAM[JOYPRegister] = 0xCF
	gb.RAM[SBRegister] = 0x00
	gb.RAM[SCRegister] = 0x7E
	gb.RAM[DIVRegister] = 0xAB
	gb.RAM[TIMARegister] = 0x00
	gb.RAM[TMARegister] = 0x00
	gb.RAM[TACRegister] = 0xF8
	gb.RAM[IFRegister] = 0xE1
	gb.RAM[AUD1SWEEPRegister] = 0x80
	gb.RAM[AUD1LENRegister] = 0xBF
	gb.RAM[AUD1ENVRegister] = 0xF3
	gb.RAM[AUD1LOWRegister] = 0xFF
	gb.RAM[AUD1HIGHRegister] = 0xBF
	gb.RAM[AUD2LENRegister] = 0x3F
	gb.RAM[AUD2ENVRegister] = 0x00
	gb.RAM[AUD2LOWRegister] = 0xFF
	gb.RAM[AUD2HIGHRegister] = 0xBF
	gb.RAM[AUD3ENARegister] = 0x7F
	gb.RAM[AUD3LENRegister] = 0xFF
	gb.RAM[AUD3LEVELRegister] = 0x9F
	gb.RAM[AUD3LOWRegister] = 0xFF
	gb.RAM[AUD3HIGHRegister] = 0xBF
	gb.RAM[AUD4LENRegister] = 0xFF
	gb.RAM[AUD4ENVRegister] = 0x00
	gb.RAM[AUD4POLYRegister] = 0x00
	gb.RAM[AUD4GORegister] = 0xBF
	gb.RAM[AUDVOLRegister] = 0x77
	gb.RAM[AUDTERMRegister] = 0xF3
	gb.RAM[AUDENARegister] = 0xF1
	gb.RAM[LCDCRegister] = 0x91
	gb.RAM[STATRegister] = 0x85
	gb.RAM[SCYRegister] = 0x00
	gb.RAM[SCXRegister] = 0x00
	gb.RAM[LYRegister] = 0x00
	gb.RAM[LYCRegister] = 0x00
	gb.RAM[DMARegister] = 0xFF
	gb.RAM[BGPRegister] = 0xFC
	gb.RAM[OBP0Register] = 0x00 // 0x00 or 0xFF
	gb.RAM[OBP1Register] = 0x00 // 0x00 or 0xFF
	gb.RAM[WYRegister] = 0x00
	gb.RAM[WXRegister] = 0x00
	gb.RAM[IERegister] = 0x00

	return gb
}
