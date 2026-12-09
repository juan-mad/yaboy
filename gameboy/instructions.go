package gameboy

func (gb *GameBoy) DoHandleInterrupt(interrupt bool) {
	if !interrupt {
		return
	}
	// M1
	// Decreases PC by one, taking into account that the current opcode will not be executed instantly and we have
	// already advanced PC.
	gb.Reg.DecreasePC()

	// M2
	gb.Reg.DecreaseSP()

	// M3
	gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
	gb.Reg.DecreaseSP()

	// M4
	gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())

	// assign PC the address of the correct interrupt handler
	// Priority: Bit 0 > Bit 1 > Bit 2 > Bit 3 > Bit 4

	interrupts := gb.ReadInterruptFlag() & gb.ReadInterruptEnable()

	if interrupts&0b1 == 1 { // INT 0x40, VBlank interrupt
		gb.WritePC(0x0040)
		gb.ResetVBlankInterruptFlag()

	} else if interrupts&0b10 == 0b10 { // INT 0x48, STAT interrupt (LCD)
		gb.WritePC(0x0048)
		gb.ResetLCDInterruptFlag()

	} else if interrupts&0b100 == 0b100 { // INT0x50, Timer interrupt
		gb.WritePC(0x0050)
		gb.ResetTimerInterruptFlag()

	} else if interrupts&0b1000 == 0b1000 { // INT 0x58, Serial interrupt
		gb.WritePC(0x0058)
		gb.ResetSerialInterruptFlag()

	} else if interrupts&0b10000 == 0b10000 { // INT 0x60, Joypad interrupt
		gb.WritePC(0x0060)
		gb.ResetJoypadInterruptFlag()
	}

	// Reset IME
	gb.Reg.IME = false

	// M5, generic fetch
	opcode, interrupt := gb.FetchCycle(gb.Reg.PC)
	gb.Reg.IR = opcode

	gb.IncreasePC()
	// cancel halting if we were halted
	gb.IsHalted = false
}

// ExecuteInstruction executes the following instruction with the already fetched opcode
// executing the instructions and fetching the next opcode
func (gb *GameBoy) ExecuteInstruction() {

	if gb.InvalidOpcodeReached {
		// We get stuck here, forevah
		return
	}

	var interrupt bool
	var opcode uint8

	if !gb.Started {
		// Only fetch cycle
		// M1
		gb.Started = true
		opcode = 0x00 // NOP
		interrupt = false

		gb.Reg.IR = opcode
		gb.TickMCycle()
		return
	}

	enableIMEAfterThis := gb.IMEEnablePending
	gb.IMEEnablePending = false

	opcode = gb.Reg.IR

	if !gb.IsHalted {
		switch opcode {
		case 0x00: // NOP
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x01: // LD BC, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteBC((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0x02: // LD [BC], A
			// M2
			gb.WriteOnAddress(gb.Reg.ReadA(), gb.Reg.ReadBC())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x03: // INC BC
			// M2
			gb.Reg.WriteBC(gb.Reg.ReadBC() + 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x04: // INC B
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadB(), 1)
			gb.Reg.WriteB(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x05: // DEC B
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadB(), 1)
			gb.Reg.WriteB(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x06: // LD B, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(Z)
			gb.TickMCycle()

		case 0x07: // RLCA
			// M2/M1
			result, carry := RotateLeftCircular(gb.Reg.ReadA())

			gb.Reg.SetZeroFlag(false)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(result)
			gb.TickMCycle()

		case 0x08: // LD (nn), SP
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			target := (uint16(W) << 8) | uint16(Z)

			// M4
			gb.WriteOnAddress(byte(gb.Reg.ReadSP()&0xFF), target)
			target = target + 1
			gb.TickMCycle()

			// M5
			gb.WriteOnAddress(byte(gb.Reg.ReadSP()>>8), target)
			gb.TickMCycle()

			// M6/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x09: // ADD HL, BC
			// M2
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadL(), gb.Reg.ReadC())
			gb.Reg.WriteL(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry = AddUnsigned8Carry(gb.Reg.ReadH(), gb.Reg.ReadB(), carry)
			gb.Reg.WriteH(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x0A: // LD A, [BC]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadBC())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0x0B: // DEC BC
			// M2
			gb.Reg.WriteBC(gb.Reg.ReadBC() - 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x0C: // INC C
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadC(), 1)
			gb.Reg.WriteC(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x0D:
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadC(), 1)
			gb.Reg.WriteC(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x0E: // LD C, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(Z)
			gb.TickMCycle()

		case 0x0F: // RRCA
			// M2/M1
			result, carry := RotateRightCircular(gb.Reg.ReadA())

			gb.Reg.SetZeroFlag(false)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(result)
			gb.TickMCycle()

		case 0x10: // STOP
			return
		case 0x11: // LD DE, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteDE((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0x12: // LD [DE], A
			// M2
			gb.WriteOnAddress(gb.Reg.ReadA(), gb.Reg.ReadDE())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode
			gb.TickMCycle()

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x13: // INC DE
			// M2
			gb.Reg.WriteDE(gb.Reg.ReadDE() + 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x14: // INC D
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadD(), 1)
			gb.Reg.WriteD(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x15: // DEC D
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadD(), 1)
			gb.Reg.WriteD(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x16: // LD D, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(Z)
			gb.TickMCycle()

		case 0x17: // RLA
			// M2/M1
			result, carry := RotateLeft(gb.Reg.ReadA(), gb.Reg.ReadCarryFlag())

			gb.Reg.SetZeroFlag(false)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(result)
			gb.TickMCycle()

		case 0x18: // JR e
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			Z_sign := (Z >> 7) == 0b1

			result, _, carry := AddUnsigned8(Z, uint8(gb.Reg.ReadPC()&0xFF))
			Z = result

			var adj uint8
			if carry && !Z_sign {
				adj = 1
			} else if !carry && Z_sign {
				adj = 0xFF
			} else {
				adj = 0
			}
			W := uint8(gb.Reg.ReadPC()>>8) + adj
			gb.TickMCycle()

			// M4/M1
			target := uint16(W)<<8 | uint16(Z)
			opcode, interrupt = gb.FetchCycle(target)
			gb.Reg.IR = opcode

			gb.WritePC(target + 1)
			gb.TickMCycle()

		case 0x19: // ADD HL, DE
			// M2
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadL(), gb.Reg.ReadE())
			gb.Reg.WriteL(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry = AddUnsigned8Carry(gb.Reg.ReadH(), gb.Reg.ReadD(), carry)
			gb.Reg.WriteH(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x1A: // LD A, [DE]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadDE())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0x1B: // DEC DE
			// M2
			gb.Reg.WriteDE(gb.Reg.ReadDE() - 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x1C: // INC E
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadE(), 1)
			gb.Reg.WriteE(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x1D: // DEC E
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadE(), 1)
			gb.Reg.WriteE(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x1E: // LD E, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(Z)
			gb.TickMCycle()

		case 0x1F: // RRA
			// M2/M1
			result, carry := RotateRight(gb.Reg.ReadA(), gb.Reg.ReadCarryFlag())

			gb.Reg.SetZeroFlag(false)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(result)
			gb.TickMCycle()

		case 0x20: // JR NZ, e8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if !gb.Reg.ReadZeroFlag() {
				// M3
				Z_sign := (Z >> 7) == 0b1

				result, _, carry := AddUnsigned8(Z, uint8(gb.Reg.ReadPC()&0xFF))
				Z = result

				var adj uint8
				if carry && !Z_sign {
					adj = 1
				} else if !carry && Z_sign {
					adj = 0xFF
				} else {
					adj = 0
				}
				W := uint8(gb.Reg.ReadPC()>>8) + adj
				gb.TickMCycle()

				// M4/M1
				target := uint16(W)<<8 | uint16(Z)
				opcode, interrupt = gb.FetchCycle(target)
				gb.Reg.IR = opcode

				gb.WritePC(target + 1)
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0x21: // LD HL, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteHL((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0x22: // LD [HL+], A
			// M2
			gb.WriteOnAddress(gb.Reg.ReadA(), gb.Reg.ReadHL())
			gb.Reg.WriteHL(gb.Reg.ReadHL() + 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x23: // INC HL
			// M2
			gb.Reg.WriteHL(gb.Reg.ReadHL() + 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x24: // INC H
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadH(), 1)
			gb.Reg.WriteH(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x25: // DEC H
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadH(), 1)
			gb.Reg.WriteH(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x26: // LD H, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(Z)
			gb.TickMCycle()

		case 0x27: // DAA
			// https://blog.ollien.com/posts/gb-daa
			// M2/M1
			var offset uint16
			var shouldCarry bool = false

			a_value := gb.Reg.ReadA()
			if (!gb.Reg.ReadSubstractionFlag() && ((a_value & 0xF) > 0x09)) || gb.Reg.ReadHalfCarryFlag() {
				offset = offset | 0x06
			}

			if (!gb.Reg.ReadSubstractionFlag() && (a_value > 0x99)) || gb.Reg.ReadCarryFlag() {
				offset = offset | 0x60
				shouldCarry = true
			}

			var result uint8
			if !gb.Reg.ReadSubstractionFlag() {
				result = uint8(uint16(a_value) + offset)
			} else {
				result = uint8(uint16(a_value) - offset)
			}

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(shouldCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(result)
			gb.TickMCycle()

		case 0x28: // JR Z, e8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if gb.Reg.ReadZeroFlag() {
				// M3
				Z_sign := (Z >> 7) == 0b1

				result, _, carry := AddUnsigned8(Z, uint8(gb.Reg.ReadPC()&0xFF))
				Z = result

				var adj uint8
				if carry && !Z_sign {
					adj = 1
				} else if !carry && Z_sign {
					adj = 0xFF
				} else {
					adj = 0
				}
				W := uint8(gb.Reg.ReadPC()>>8) + adj
				gb.TickMCycle()

				// M4/M1
				target := uint16(W)<<8 | uint16(Z)
				opcode, interrupt = gb.FetchCycle(target)
				gb.Reg.IR = opcode

				gb.WritePC(target + 1)
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0x29: // ADD HL, HL
			// M2
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadL(), gb.Reg.ReadL())
			gb.Reg.WriteL(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry = AddUnsigned8Carry(gb.Reg.ReadH(), gb.Reg.ReadH(), carry)
			gb.Reg.WriteH(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x2A: // LD A, [HL+]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.Reg.WriteHL(gb.Reg.ReadHL() + 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0x2B: // DEC HL
			// M2
			gb.Reg.WriteHL(gb.Reg.ReadHL() - 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x2C: // INC L
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadL(), 1)
			gb.Reg.WriteL(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x2D: // DEC L
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadL(), 1)
			gb.Reg.WriteL(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x2E: // LD L, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(Z)
			gb.TickMCycle()

		case 0x2F: // CPL
			// M2/M1
			gb.Reg.WriteA(^gb.Reg.ReadA())
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(true)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x30: // JR NC, e8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if !gb.Reg.ReadCarryFlag() {
				// M3
				Z_sign := (Z >> 7) == 0b1

				result, _, carry := AddUnsigned8(Z, uint8(gb.Reg.ReadPC()&0xFF))
				Z = result

				var adj uint8
				if carry && !Z_sign {
					adj = 1
				} else if !carry && Z_sign {
					adj = 0xFF
				} else {
					adj = 0
				}
				W := uint8(gb.Reg.ReadPC()>>8) + adj
				gb.TickMCycle()

				// M4/M1
				target := uint16(W)<<8 | uint16(Z)
				opcode, interrupt = gb.FetchCycle(target)
				gb.Reg.IR = opcode

				gb.WritePC(target + 1)
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0x31: // LD SP, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteSP((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0x32: // LD [HL-], A
			// M2
			gb.WriteOnAddress(gb.Reg.ReadA(), gb.Reg.ReadHL())
			gb.Reg.WriteHL(gb.Reg.ReadHL() - 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x33: // INC SP
			// M2
			gb.Reg.WriteSP(gb.Reg.ReadSP() + 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x34: // INC [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, _ := AddUnsigned8(Z, 1)
			gb.WriteOnAddress(result, gb.Reg.ReadHL())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x35:
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, _ := SubstractUnsigned8(Z, 1)
			gb.WriteOnAddress(result, gb.Reg.ReadHL())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x36: // LD [HL], n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(Z, gb.Reg.ReadHL())
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x37: // SCF
			// M2/M1
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(true)
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x38: // JR C, e8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if gb.Reg.ReadCarryFlag() {
				// M3
				Z_sign := (Z >> 7) == 0b1

				result, _, carry := AddUnsigned8(Z, uint8(gb.Reg.ReadPC()&0xFF))
				Z = result

				var adj uint8
				if carry && !Z_sign {
					adj = 1
				} else if !carry && Z_sign {
					adj = 0xFF
				} else {
					adj = 0
				}
				W := uint8(gb.Reg.ReadPC()>>8) + adj
				gb.TickMCycle()

				// M4/M1
				target := uint16(W)<<8 | uint16(Z)
				opcode, interrupt = gb.FetchCycle(target)
				gb.Reg.IR = opcode

				gb.WritePC(target + 1)
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0x39: // ADD HL, SP
			// M2
			sp_value := gb.Reg.ReadSP()
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadL(), uint8(sp_value&0xFF))
			gb.Reg.WriteL(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry = AddUnsigned8Carry(gb.Reg.ReadH(), uint8(sp_value>>8), carry)
			gb.Reg.WriteH(result)

			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x3A: // LD A, [HL-]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.Reg.WriteHL(gb.Reg.ReadHL() - 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0x3B: // DEC SP
			// M2
			gb.Reg.WriteSP(gb.Reg.ReadSP() - 1)
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x3C: // INC A
			// M2/M1
			result, halfCarry, _ := AddUnsigned8(gb.Reg.ReadA(), 1)
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x3D: // DEC A
			// M2/M1
			result, halfCarry, _ := SubstractUnsigned8(gb.Reg.ReadA(), 1)
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x3E: // LD A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.PC)
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0x3F: // CCF
			// M2/M1
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(!gb.Reg.ReadCarryFlag())

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x40: // LD B, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x41: // LD B, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x42: // LD B, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x43: // LD B, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x44: // LD B, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x45: // LD B, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x46: // LD B, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(Z)
			gb.TickMCycle()

		case 0x47: //  LD B, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteB(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x48: // LD C, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x49: // LD C, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x4A: // LD C, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x4B: // LD C, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x4C: // LD C, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x4D: // LD C, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x4E: // LD C, HL
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(Z)
			gb.TickMCycle()

		case 0x4F: //  LD C, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteC(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x50: // LD D, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x51: // LD D, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x52: // LD D, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x53: // LD D, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x54: // LD D, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x55: // LD D, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x56: // LD D, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(Z)
			gb.TickMCycle()

		case 0x57: //  LD D, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteD(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x58: // LD E, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x59: // LD E, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x5A: // LD E, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x5B: // LD E, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x5C: // LD E, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x5D: // LD E, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x5E: // LD E, B
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(Z)
			gb.TickMCycle()

		case 0x5F: //  LD E, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteE(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x60: // LD H, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x61: // LD H, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x62: // LD H, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x63: // LD H, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x64: // LD H, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x65: // LD H, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x66: // LD H, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(Z)
			gb.TickMCycle()

		case 0x67: //  LD H, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x68: // LD L, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x69: // LD L, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x6A: // LD L, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x6B: // LD L, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x6C: // LD L, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x6D: // LD L, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x6E: // LD L, B
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(Z)
			gb.TickMCycle()

		case 0x6F: //  LD L, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteL(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x70: // LD [HL], B
			// M2
			gb.WriteOnAddress(gb.Reg.ReadB(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x71: // LD [HL], C
			// M2
			gb.WriteOnAddress(gb.Reg.ReadC(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x72: // LD [HL], D
			// M2
			gb.WriteOnAddress(gb.Reg.ReadD(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x73: // LD [HL], E
			// M2
			gb.WriteOnAddress(gb.Reg.ReadE(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x74: // LD [HL], H
			// M2
			gb.WriteOnAddress(gb.Reg.ReadH(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x75: // LD [HL], L
			// M2
			gb.WriteOnAddress(gb.Reg.ReadL(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x76: // HALT
			// M2/M1
			pending := (gb.ReadInterruptEnable()&gb.ReadInterruptFlag()&0x1F != 0)
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)

			// HALT bug
			if !gb.Reg.IME && pending {
				// No PC increment!
				gb.IsHalted = false
				
				// IF EI preceded HALT, dispatch as soon as the delayed IME enable
				// takes effect below.
				interrupt = enableIMEAfterThis
			} else {
				gb.IncreasePC()
				gb.IsHalted = true
			}

			gb.Reg.IR = opcode
			gb.TickMCycle()

		case 0x77: //  LD [HL], A
			// M2
			gb.WriteOnAddress(gb.Reg.ReadA(), gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x78: // LD A, B
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadB())
			gb.TickMCycle()

		case 0x79: // LD A, C
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadC())
			gb.TickMCycle()

		case 0x7A: // LD A, D
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadD())
			gb.TickMCycle()

		case 0x7B: // LD A, E
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadE())
			gb.TickMCycle()

		case 0x7C: // LD A, H
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadH())
			gb.TickMCycle()

		case 0x7D: // LD A, L
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadL())
			gb.TickMCycle()

		case 0x7E: // LD A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0x7F: // LD A, A
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteA(gb.Reg.ReadA())
			gb.TickMCycle()

		case 0x80: // ADD A, B
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadB())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x81: // ADD A, C
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadC())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x82: // ADD A, D
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadD())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x83: // ADD A, E
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadE())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x84: // ADD A, H
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadH())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x85: // ADD A, L
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadL())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x86: // ADD A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), Z)
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x87: // ADD A, A
			// M2/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadA())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x88: // ADC A, B
			// M2/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadB(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x89: // ADC A, C
			// M2/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadC(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x8A: // ADC A, D
			// M2/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadD(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x8B: // ADC A, E
			// M2/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadE(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x8C: // ADC A, H
			// M2/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadH(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x8D: // ADC A, L
			// M2/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadL(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x8E: // ADC A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), Z, gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x8F: // ADC A, A
			// M2/M1
			result, halfCarry, carry := AddUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadA(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x90: // SUB A, B
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadB())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x91: // SUB A, C
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadC())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x92: // SUB A, D
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadD())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x93: // SUB A, E
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadE())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x94: // SUB A, H
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadH())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x95: // SUB A, L
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadL())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x96: // SUB A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), Z)
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x97: // SUB A, A
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadA())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x98: // SBC A, B
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadB(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x99: // SBC A, C
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadC(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x9A: // SBC A, D
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadD(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x9B: // SBC A, E
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadE(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x9C: // SBC A, H
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadH(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x9D: // SBC A, L
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadL(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x9E: // SBC A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()
			// M3/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), Z, gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0x9F: // SBC A, A
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), gb.Reg.ReadA(), gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA0: // AND A, B
			// M2/M1
			result := gb.Reg.ReadA() & gb.Reg.ReadB()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA1: // AND A, C
			// M2/M1
			result := gb.Reg.ReadA() & gb.Reg.ReadC()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA2: // AND A, D
			// M2/M1
			result := gb.Reg.ReadA() & gb.Reg.ReadD()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA3: // AND A, E
			// M2/M1
			result := gb.Reg.ReadA() & gb.Reg.ReadE()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA4: // AND A, H
			// M2/M1
			result := gb.Reg.ReadA() & gb.Reg.ReadH()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA5: // AND A, L
			// M2/M1
			result := gb.Reg.ReadA() & gb.Reg.ReadL()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA6: // AND A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result := gb.Reg.ReadA() & Z
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA7: // AND A, A
			// M2/M1
			// result is always equal to A
			result := gb.Reg.ReadA() & gb.Reg.ReadA()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA8: // XOR A, B
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadB()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xA9: // XOR A, C
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadC()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xAA: // XOR A, D
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadD()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xAB: // XOR A, E
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadE()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xAC: // XOR A, H
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadH()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xAD: // XOR A, L
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadL()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xAE: // XOR A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result := gb.Reg.ReadA() ^ Z
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xAF: // XOR A, A
			// M2/M1
			result := gb.Reg.ReadA() ^ gb.Reg.ReadA()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB0: // OR A, B
			// M2/M1
			result := gb.Reg.ReadA() | gb.Reg.ReadB()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB1: // OR A, C
			// M2/M1
			result := gb.Reg.ReadA() | gb.Reg.ReadC()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB2: // OR A, D
			// M2/M1
			result := gb.Reg.ReadA() | gb.Reg.ReadD()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB3: // OR A, E
			// M2/M1
			result := gb.Reg.ReadA() | gb.Reg.ReadE()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB4: // OR A, H
			// M2/M1
			result := gb.Reg.ReadA() | gb.Reg.ReadH()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB5: // OR A, L
			// M2/M1
			result := gb.Reg.ReadA() | gb.Reg.ReadL()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB6: // OR A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result := gb.Reg.ReadA() | Z
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB7: // OR A, A
			// M2/M1

			// does nothing
			result := gb.Reg.ReadA() | gb.Reg.ReadA()
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB8: // CP A, B
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadB())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xB9: // CP A, C
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadC())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xBA: // CP A, D
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadD())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xBB: // CP A, E
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadE())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xBC: // CP A, H
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadH())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xBD: // CP A, L
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadL())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xBE: // CP A, [HL]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), Z)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xBF: // CP A, A
			// M2/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), gb.Reg.ReadA())
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xC0: // RET NZ
			// M2
			gb.TickMCycle()
			if !gb.Reg.ReadZeroFlag() {
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M4
				W := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M5
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M6/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xC1: // POP BC
			// this instruction does not do calculations that affect flags
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteBC((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0xC2: // JP NZ, n16
			// absolute address is always read, even if no jump happens!
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if !gb.Reg.ReadZeroFlag() { // NZ condition is true
				// M4
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M4/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xC3: // JP n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M4
			gb.WritePC(uint16(W)<<8 | uint16(Z))
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xC4: // CALL NZ, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if !gb.Reg.ReadZeroFlag() {
				// M4
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M5
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M6
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M7/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M4/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xC5: // PUSH BC
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(byte(gb.Reg.ReadBC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(byte(gb.Reg.ReadBC()&0xFF), gb.Reg.ReadSP())
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xC6: // ADD A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry := AddUnsigned8(gb.Reg.ReadA(), Z)
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xC7: // RST 0x00
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0000)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xC8: // RET Z
			// M2
			gb.TickMCycle()
			if gb.Reg.ReadZeroFlag() {
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M4
				W := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M5
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M6/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xC9: // RET
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M4
			gb.WritePC(uint16(W)<<8 | uint16(Z))
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xCA: // JP Z, n16
			// absolute address is always read, even if no jump happens!
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if gb.Reg.ReadZeroFlag() { // Z condition is true
				// M4
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M4/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xCB: // PREFIX
			// M2
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

			switch opcode {
			case 0x00: // RLC B
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadB())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x01: // RLC C
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadC())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x02: // RLC D
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadD())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x03: // RLC E
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadE())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x04: // RLC H
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadH())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x05: // RLC L
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadL())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x06: // RLC [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := RotateLeftCircular(Z)
				gb.TickMCycle()

				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x07: // RLC A
				// M3/M1
				result, carry := RotateLeftCircular(gb.Reg.ReadA())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x08: // RRC B
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadB())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x09: // RRC C
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadC())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x0A: // RRC D
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadD())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x0B: // RRC E
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadE())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x0C: // RRC H
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadH())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x0D: // RRC L
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadL())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x0E: // RRC [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := RotateRightCircular(Z)
				gb.TickMCycle()

				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x0F: // RRC A
				// M3/M1
				result, carry := RotateRightCircular(gb.Reg.ReadA())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x10: // RL B
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadB(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x11: // RL C
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadC(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x12: // RL D
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadD(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x13: // RL E
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadE(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x14: // RL H
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadH(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x15: // RL L
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadL(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x16: // RL [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := RotateLeft(Z, gb.Reg.ReadCarryFlag())
				gb.TickMCycle()

				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x17: // RL A
				// M3/M1
				result, carry := RotateLeft(gb.Reg.ReadA(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x18: // RR B
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadB(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x19: // RR C
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadC(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x1A: // RR D
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadD(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x1B: // RR E
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadE(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x1C: // RR H
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadH(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x1D: // RR L
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadL(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x1E: // RR [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := RotateRight(Z, gb.Reg.ReadCarryFlag())
				gb.TickMCycle()

				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x1F: // RR A
				// M3/M1
				result, carry := RotateRight(gb.Reg.ReadA(), gb.Reg.ReadCarryFlag())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x20: // SLA B
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadB())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x21: // SLA C
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadC())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x22: // SLA D
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadD())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x23: // SLA E
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadE())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x24: // SLA H
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadH())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x25: // SLA L
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadL())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x26: // SLA [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := ShiftLeftArithmetic(Z)
				gb.TickMCycle()
				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x27: // SLA A
				// M3/M1
				result, carry := ShiftLeftArithmetic(gb.Reg.ReadA())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x28: // SRA B
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadB())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x29: // SRA C
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadC())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x2A: // SRA D
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadD())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x2B: // SRA E
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadE())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x2C: // SRA H
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadH())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x2D: // SRA L
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadL())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x2E: // SRA [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := ShiftRightArithmetic(Z)
				gb.TickMCycle()
				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x2F: // SRA A
				// M3/M1
				result, carry := ShiftRightArithmetic(gb.Reg.ReadA())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x30: // SWAP B
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadB())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x31: // SWAP C
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadC())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x32: // SWAP D
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadD())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x33: // SWAP E
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadE())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x34: // SWAP H
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadH())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x35: // SWAP L
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadL())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x36: // SWAP [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result := SwapNibbles(Z)
				gb.TickMCycle()
				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x37: // SWAP A
				// M3/M1
				result := SwapNibbles(gb.Reg.ReadA())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(false)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x38: // SRL B
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadB())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteB(result)
				gb.TickMCycle()

			case 0x39: // SRL C
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadC())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteC(result)
				gb.TickMCycle()

			case 0x3A: // SRL D
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadD())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteD(result)
				gb.TickMCycle()

			case 0x3B: // SRL E
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadE())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteE(result)
				gb.TickMCycle()

			case 0x3C: // SRL H
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadH())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteH(result)
				gb.TickMCycle()

			case 0x3D: // SRL L
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadL())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteL(result)
				gb.TickMCycle()

			case 0x3E: // SRL [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				result, carry := ShiftRightLogically(Z)
				gb.TickMCycle()
				// M5/M1
				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(result, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x3F: // SRL A
				// M3/M1
				result, carry := ShiftRightLogically(gb.Reg.ReadA())

				gb.Reg.SetZeroFlag(result == 0)
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(false)
				gb.Reg.SetCarryFlag(carry)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.Reg.WriteA(result)
				gb.TickMCycle()

			case 0x40: // BIT 0, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x41: // BIT 0, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x42: // BIT 0, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x43: // BIT 0, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x44: // BIT 0, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x45: // BIT 0, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x46: // BIT 0, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x47: // BIT 0, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 0))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x48: // BIT 1, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x49: // BIT 1, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x4A: // BIT 1, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x4B: // BIT 1, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x4C: // BIT 1, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x4D: // BIT 1, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x4E: // BIT 1, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x4F: // BIT 1, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 1))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x50: // BIT 2, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x51: // BIT 2, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x52: // BIT 2, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x53: // BIT 2, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x54: // BIT 2, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x55: // BIT 2, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x56: // BIT 2, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x57: // BIT 2, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 2))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x58: // BIT 3, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x59: // BIT 3, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x5A: // BIT 3, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x5B: // BIT 3, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x5C: // BIT 3, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x5D: // BIT 3, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x5E: // BIT 3, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x5F: // BIT 3, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 3))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x60: // BIT 4, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x61: // BIT 4, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x62: // BIT 4, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x63: // BIT 4, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x64: // BIT 4, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x65: // BIT 4, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x66: // BIT 4, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x67: // BIT 4, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 4))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x68: // BIT 5, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x69: // BIT 5, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x6A: // BIT 5, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x6B: // BIT 5, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x6C: // BIT 5, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x6D: // BIT 5, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x6E: // BIT 5, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x6F: // BIT 5, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 5))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x70: // BIT 6, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x71: // BIT 6, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x72: // BIT 6, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x73: // BIT 6, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x74: // BIT 6, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x75: // BIT 6, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x76: // BIT 6, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x77: // BIT 6, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 6))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x78: // BIT 7, B
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadB(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x79: // BIT 7, C
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadC(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x7A: // BIT 7, D
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadD(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x7B: // BIT 7, E
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadE(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x7C: // BIT 7, H
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadH(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x7D: // BIT 7, L
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadL(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x7E: // BIT 7, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4/M1
				gb.Reg.SetZeroFlag(TestBit(Z, 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x7F: // BIT 7, A
				// M3/M1
				gb.Reg.SetZeroFlag(TestBit(gb.Reg.ReadA(), 7))
				gb.Reg.SetSubstractionFlag(false)
				gb.Reg.SetHalfCarryFlag(true)

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x80: // RES 0, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x81: // RES 0, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x82: // RES 0, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x83: // RES 0, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x84: // RES 0, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x85: // RES 0, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x86: // RES 0, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 0)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x87: // RES 0, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x88: // RES 1, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x89: // RES 1, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x8A: // RES 1, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x8B: // RES 1, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x8C: // RES 1, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x8D: // RES 1, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x8E: // RES 1, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 1)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x8F: // RES 1, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x90: // RES 2, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x91: // RES 2, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x92: // RES 2, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x93: // RES 2, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x94: // RES 2, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x95: // RES 2, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x96: // RES 2, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 2)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x97: // RES 2, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x98: // RES 3, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x99: // RES 3, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x9A: // RES 3, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x9B: // RES 3, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x9C: // RES 3, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x9D: // RES 3, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0x9E: // RES 3, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 3)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0x9F: // RES 3, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA0: // RES 4, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA1: // RES 4, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA2: // RES 4, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA3: // RES 4, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA4: // RES 4, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA5: // RES 4, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA6: // RES 4, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 4)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xA7: // RES 4, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA8: // RES 5, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xA9: // RES 5, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xAA: // RES 5, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xAB: // RES 5, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xAC: // RES 5, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xAD: // RES 5, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xAE: // RES 5, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 5)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xAF: // RES 5, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB0: // RES 6, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB1: // RES 6, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB2: // RES 6, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB3: // RES 6, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB4: // RES 6, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB5: // RES 6, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB6: // RES 6, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 6)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xB7: // RES 6, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB8: // RES 7, B
				// M3/M1
				gb.Reg.WriteB(ClearBit(gb.Reg.ReadB(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xB9: // RES 7, C
				// M3/M1
				gb.Reg.WriteC(ClearBit(gb.Reg.ReadC(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xBA: // RES 7, D
				// M3/M1
				gb.Reg.WriteD(ClearBit(gb.Reg.ReadD(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xBB: // RES 7, E
				// M3/M1
				gb.Reg.WriteE(ClearBit(gb.Reg.ReadE(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xBC: // RES 7, H
				// M3/M1
				gb.Reg.WriteH(ClearBit(gb.Reg.ReadH(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xBD: // RES 7, L
				// M3/M1
				gb.Reg.WriteL(ClearBit(gb.Reg.ReadL(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xBE: // RES 7, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = ClearBit(Z, 7)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xBF: // RES 7, A
				// M3/M1
				gb.Reg.WriteA(ClearBit(gb.Reg.ReadA(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC0: // SET 0, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC1: // SET 0, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC2: // SET 0, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC3: // SET 0, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC4: // SET 0, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC5: // SET 0, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC6: // SET 0, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 0)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xC7: // SET 0, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 0))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC8: // SET 1, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xC9: // SET 1, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xCA: // SET 1, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xCB: // SET 1, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xCC: // SET 1, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xCD: // SET 1, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xCE: // SET 1, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 1)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xCF: // SET 1, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 1))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD0: // SET 2, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD1: // SET 2, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD2: // SET 2, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD3: // SET 2, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD4: // SET 2, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD5: // SET 2, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD6: // SET 2, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 2)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xD7: // SET 2, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 2))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD8: // SET 3, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xD9: // SET 3, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xDA: // SET 3, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xDB: // SET 3, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xDC: // SET 3, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xDD: // SET 3, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xDE: // SET 3, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 3)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xDF: // SET 3, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 3))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE0: // SET 4, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE1: // SET 4, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE2: // SET 4, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE3: // SET 4, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE4: // SET 4, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE5: // SET 4, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE6: // SET 4, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 4)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xE7: // SET 4, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 4))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE8: // SET 5, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xE9: // SET 5, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xEA: // SET 5, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xEB: // SET 5, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xEC: // SET 5, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xED: // SET 5, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xEE: // SET 5, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 5)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xEF: // SET 5, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 5))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF0: // SET 6, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF1: // SET 6, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF2: // SET 6, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF3: // SET 6, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF4: // SET 6, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF5: // SET 6, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF6: // SET 6, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 6)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xF7: // SET 6, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 6))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF8: // SET 7, B
				// M3/M1
				gb.Reg.WriteB(SetBit(gb.Reg.ReadB(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xF9: // SET 7, C
				// M3/M1
				gb.Reg.WriteC(SetBit(gb.Reg.ReadC(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xFA: // SET 7, D
				// M3/M1
				gb.Reg.WriteD(SetBit(gb.Reg.ReadD(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xFB: // SET 7, E
				// M3/M1
				gb.Reg.WriteE(SetBit(gb.Reg.ReadE(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xFC: // SET 7, H
				// M3/M1
				gb.Reg.WriteH(SetBit(gb.Reg.ReadH(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xFD: // SET 7, L
				// M3/M1
				gb.Reg.WriteL(SetBit(gb.Reg.ReadL(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			case 0xFE: // SET 7, [HL]
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadHL())
				gb.TickMCycle()

				// M4
				Z = SetBit(Z, 7)
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()

				gb.WriteOnAddress(Z, gb.Reg.ReadHL())
				gb.TickMCycle()

			case 0xFF: // SET 7, A
				// M3/M1
				gb.Reg.WriteA(SetBit(gb.Reg.ReadA(), 7))

				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()

			}

		case 0xCC: // CALL Z, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if gb.Reg.ReadZeroFlag() {
				// M4
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M5
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M6
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M7/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xCD: // CALL n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M4
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M5
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M6
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(uint16(W)<<8 | uint16(Z))
			gb.TickMCycle()

			// M7/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xCE: // ADC A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carryOut := AddUnsigned8Carry(gb.Reg.ReadA(), Z, gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carryOut)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xCF: // RST 0x08
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0008)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xD0: // RET NC
			// M2
			gb.TickMCycle()
			if !gb.Reg.ReadCarryFlag() {
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M4
				W := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M5
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M6/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xD1: // POP DE
			// this instruction does not do calculations that affect flags
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteDE((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0xD2: // JP NC, n16
			// absolute address is always read, even if no jump happens!
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if !gb.Reg.ReadCarryFlag() { // NC condition is true
				// M4
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M4/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xD3: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xD4: // CALL NC, n16
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if !gb.Reg.ReadCarryFlag() {
				// M4
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M5
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M6
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M7/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xD5: // PUSH DE
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(byte(gb.Reg.ReadDE()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(byte(gb.Reg.ReadDE()&0xFF), gb.Reg.ReadSP())
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xD6: // SUB A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), Z)
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xD7: // RST 0x10
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0010)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xD8: // RET C
			// M2
			gb.TickMCycle()
			if gb.Reg.ReadCarryFlag() {
				// M3
				Z := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M4
				W := gb.ReadByAddress(gb.Reg.ReadSP())
				gb.Reg.IncreaseSP()
				gb.TickMCycle()

				// M5
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M6/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M3/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xD9: // RETI
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()
			// M3
			W := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()
			// M4
			gb.WritePC(uint16(W)<<8 | uint16(Z))
			gb.Reg.IME = true
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xDA: // JP C, n16
			// absolute address is always read, even if no jump happens!
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if gb.Reg.ReadCarryFlag() { // C condition is true
				// M4
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M5/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				// M4/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xDB: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xDC:
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			if gb.Reg.ReadCarryFlag() {
				// M4
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M5
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
				gb.Reg.DecreaseSP()
				gb.TickMCycle()

				// M6
				gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
				gb.WritePC(uint16(W)<<8 | uint16(Z))
				gb.TickMCycle()

				// M7/M1
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			} else {
				opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
				gb.Reg.IR = opcode

				gb.IncreasePC()
				gb.TickMCycle()
			}

		case 0xDD: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xDE: // SBC A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result, halfCarry, carry := SubstractUnsigned8Carry(gb.Reg.ReadA(), Z, gb.Reg.ReadCarryFlag())
			gb.Reg.WriteA(result)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xDF: // RST 0x18
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.TickMCycle()
			gb.Reg.DecreaseSP()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0018)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xE0: // LDH (n), A
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(gb.Reg.ReadA(), 0xFF00|uint16(Z))
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xE1: // POP HL
			// this instruction does not do calculations that affect flags
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteHL((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0xE2: // LDH [C], A
			// M2
			gb.WriteOnAddress(gb.Reg.ReadA(), 0xFF00|uint16(gb.Reg.ReadC()))
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xE3: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xE4: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xE5: // PUSH HL
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(byte(gb.Reg.ReadHL()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(byte(gb.Reg.ReadHL()&0xFF), gb.Reg.ReadSP())
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xE6: // AND A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result := gb.Reg.ReadA() & Z
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(true)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xE7: // RST 0x20
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0020)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xE8: // ADD SP, e
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			sp_value := gb.Reg.ReadSP()
			lowResult, halfCarry, carry := AddUnsigned8(uint8(sp_value&0xFF), Z)

			gb.Reg.SetZeroFlag(false)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)
			gb.TickMCycle()

			// M4
			result := uint8(sp_value >> 8) // MSB
			if (Z >> 7) == 0b1 {
				result = result + 0xFF
			}
			if gb.Reg.ReadCarryFlag() {
				result = result + 0b1
			}
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteSP((uint16(result) << 8) | uint16(lowResult))
			gb.TickMCycle()

		case 0xE9:
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadHL())
			gb.Reg.IR = opcode

			gb.WritePC(gb.Reg.ReadHL() + 1)
			gb.TickMCycle()

		case 0xEA: // LD (nn), A
			// M2
			Z := uint16(gb.ReadByAddress(gb.Reg.ReadPC()))
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := uint16(gb.ReadByAddress(gb.Reg.ReadPC()))
			gb.IncreasePC()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(gb.Reg.ReadA(), (W<<8)|Z)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xEB: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xEC: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xED: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xEE: // XOR A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result := gb.Reg.ReadA() ^ Z
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xEF:
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0028)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xF0: // LDH A, [C]
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			Z = gb.ReadByAddress(0xFF00 | uint16(Z))
			gb.TickMCycle()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0xF1: // POP AF
			// this instruction does not do calculations that affect flags, BUT
			// replaces all flags from what is read from memory
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()

			// M3
			W := gb.ReadByAddress(gb.Reg.ReadSP())
			gb.Reg.IncreaseSP()

			// M4/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteAF((uint16(W) << 8) | uint16(Z))
			gb.TickMCycle()

		case 0xF2: // LDH A, [C]
			// M2
			Z := gb.ReadByAddress(0xFF00 | uint16(gb.Reg.ReadC()))
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.Reg.WriteA(Z)
			gb.TickMCycle()

		case 0xF3: // DI
			// Disables interrupt handling by setting IME=0 and cancelling any scheduled effects of the
			// EI instruction if any.
			// M2/M1
			gb.Reg.IR = gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.Reg.IME = false
			interrupt = false
			enableIMEAfterThis = false
			gb.TickMCycle()

		case 0xF4: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xF5: // PUSH AF
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(byte(gb.Reg.ReadAF()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(byte(gb.Reg.ReadAF()&0xFF), gb.Reg.ReadSP())
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xF6: // OR A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3/M1
			result := gb.Reg.ReadA() | Z
			gb.Reg.WriteA(result)

			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(false)
			gb.Reg.SetCarryFlag(false)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xF7: // RST 0x30
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0030)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xF8: // LD HL, SP+e
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			result, halfCarry, carry := AddUnsigned8(uint8(gb.Reg.ReadSP()&0xFF), Z)

			gb.Reg.WriteL(result)

			gb.Reg.SetZeroFlag(false)
			gb.Reg.SetSubstractionFlag(false)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)
			gb.TickMCycle()

			// M4/M1
			result = uint8(gb.Reg.ReadSP() >> 8)
			if (Z >> 7) == 0b1 {
				result = result + 0xFF
			}
			if gb.Reg.ReadCarryFlag() {
				result = result + 0b1
			}

			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.Reg.WriteH(result)
			gb.TickMCycle()

		case 0xF9: // LD SP, HL
			// M2
			gb.Reg.WriteSP(gb.Reg.ReadHL())
			gb.TickMCycle()

			// M3/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xFA: // LD A, (nn)
			// M2
			Z := uint16(gb.ReadByAddress(gb.Reg.ReadPC()))
			gb.IncreasePC()
			gb.TickMCycle()

			// M3
			W := uint16(gb.ReadByAddress(gb.Reg.ReadPC()))
			gb.IncreasePC()
			gb.TickMCycle()

			// M4
			value := gb.ReadByAddress((W << 8) | Z)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.ReadPC())
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.Reg.WriteA(value)
			gb.TickMCycle()

		case 0xFB: // EI
			// Schedules interrupt handling to be enabled after the next machine cycle.
			// M2/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()

			gb.IMEEnablePending = true
			gb.TickMCycle()

		case 0xFC: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xFD: // invalid opcode
			gb.InvalidOpcodeReached = true
			return

		case 0xFE: // CP A, n8
			// M2
			Z := gb.ReadByAddress(gb.Reg.ReadPC())
			gb.IncreasePC()
			gb.TickMCycle()
			// M3/M1
			result, halfCarry, carry := SubstractUnsigned8(gb.Reg.ReadA(), Z)
			gb.Reg.SetZeroFlag(result == 0)
			gb.Reg.SetSubstractionFlag(true)
			gb.Reg.SetHalfCarryFlag(halfCarry)
			gb.Reg.SetCarryFlag(carry)

			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		case 0xFF: // RST 0x38
			// M2
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M3
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()>>8), gb.Reg.ReadSP())
			gb.Reg.DecreaseSP()
			gb.TickMCycle()

			// M4
			gb.WriteOnAddress(uint8(gb.Reg.ReadPC()&0xFF), gb.Reg.ReadSP())
			gb.WritePC(0x0038)
			gb.TickMCycle()

			// M5/M1
			opcode, interrupt = gb.FetchCycle(gb.Reg.PC)
			gb.Reg.IR = opcode

			gb.IncreasePC()
			gb.TickMCycle()

		}
		if enableIMEAfterThis {
			gb.Reg.IME = true
		}

	} else {
		gb.TickMCycle()
		pending := gb.ReadInterruptEnable() & gb.ReadInterruptFlag() & 0x1F != 0
		if pending {
			gb.IsHalted = false
			interrupt = gb.Reg.IME
		}
	}

	gb.DoHandleInterrupt(interrupt)

}
