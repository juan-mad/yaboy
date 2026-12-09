package gameboy

func (gb *GameBoy) IncreasePC() {
	gb.PreviousPC = gb.Reg.ReadPC()
	gb.Reg.IncreasePC()
}

func (gb *GameBoy) WritePC(value uint16) {
	gb.PreviousPC = gb.Reg.ReadPC()
	gb.Reg.WritePC(value)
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
		gb.Timer.SystemClock = 0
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
