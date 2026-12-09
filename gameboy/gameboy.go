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
	PreviousPC           uint16
	IsHalted bool
}

func NewGameBoy() GameBoy {
	// mimick initial state of DMG after boot rom

	gb := GameBoy{
		TestBuffer: &bytes.Buffer{},
	}

	gb.Reg.WriteA(0x01)
	gb.Reg.SetZeroFlag(true)
	gb.Reg.SetSubstractionFlag(false)
	// TODO
	gb.Reg.SetHalfCarryFlag(true)
	gb.Reg.SetCarryFlag(true)
	//

	gb.Reg.WriteB(0x00)
	gb.Reg.WriteC(0x13)
	gb.Reg.WriteD(0x00)
	gb.Reg.WriteE(0xD8)
	gb.Reg.WriteH(0x01)
	gb.Reg.WriteL(0x4D)
	gb.Reg.WritePC(0x0100)
	gb.PreviousPC = 0xFF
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
