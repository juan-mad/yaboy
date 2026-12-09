package tui

import (
	"fmt"
	"strings"
	"yaboy/decompiler"
	"yaboy/gameboy"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const MAIN_PAGE = "main-page"
const MENU_PAGE = "menu-page"
const DEBUG_PAGE = "debug-page"
const IMPORT_BINARY_INSTRUCTIONS_PAGE = "import-bin-instructions-page"
const LOAD_CARTRIDGE_PAGE = "load-cartridge-page"
const TOGGLE_BREAKPOINT_PAGE = "toggle-breakpoint-page"
const INPUT_MEMORY_ADDRESS_PAGE = "memory-address-page"
const SET_PROGRAM_COUNTER_MEMORY_ADDRESS_PAGE = "set-program-counter-at-memory-address-page"

type State struct {
	menuOpen      bool
	debugOpen     bool
	previousFocus *tview.Primitive
}

type Tui struct {
	app                   *tview.Application
	pages                 *tview.Pages
	gameboy               *gameboy.GameBoy
	state                 State
	mainPage              MainPage
	menuPage              MenuPage
	debugPage             DebugPage
	toggleBreakpointPage  ToggleBreakpointPage
	loadCartridgePage     LoadCartridgePage
	setProgramCounterPage SetProgramCounterAtMemoryAddressPage
	breakpoints           map[uint16]struct{}
}

func (tui *Tui) UpdateRAMView() {
	// Clear current text
	tui.mainPage.ramView.Clear()

	// Update RAM text to current state
	var text strings.Builder

	opcodes := tui.gameboy.RAM[:]
	instructions, lengths, err := decompiler.DecodeBytes(opcodes)
	if err != nil {
		panic(err)
	}
	address := 0

	for i, instruction := range instructions {
		_, isBreakpoint := tui.breakpoints[uint16(address)]
		if address == int(tui.gameboy.PreviousPC) {
			fmt.Fprintf(&text, "[\"%d\"][black:#27bef5][%#04x]\t%#02x\t\t%s[-:-:-:-]", address, address, opcodes[address], tview.Escape(instruction))
		} else {
			fmt.Fprintf(&text, "[\"%d\"][%#04x]\t%#02x\t\t%s", address, address, opcodes[address], tview.Escape(instruction))
		}

		if isBreakpoint {
			fmt.Fprintf(&text, "\t[#880000]<-- breakpoint[-:-:-:-]")
		}

		for offset := 1; offset < int(lengths[i]); offset++ {
			operandAddress := address + offset
			_, isBreakpoint := tui.breakpoints[uint16(operandAddress)]
			if operandAddress == int(tui.gameboy.Reg.ReadPC()) {
				fmt.Fprintf(&text, "\n[black:#27bef5][%#04x]\t%#02x[-:-:-:-]", operandAddress, opcodes[operandAddress])
			} else {
				fmt.Fprintf(&text, "\n[%#04x]\t%#02x", operandAddress, opcodes[operandAddress])
			}
			if isBreakpoint {
				fmt.Fprintf(&text, "\t[#880000]<-- breakpoint[-:-:-:-]")
			}
		}
		fmt.Fprintf(&text, "[\"\"]\n")
		address += int(lengths[i])
	}
	tui.mainPage.ramView.SetText(text.String())
}

func (tui *Tui) UpdateRegisterTables() {
	regA := tui.gameboy.Reg.ReadA()
	regF := tui.gameboy.Reg.ReadF()
	regB := tui.gameboy.Reg.ReadB()
	regC := tui.gameboy.Reg.ReadC()
	regD := tui.gameboy.Reg.ReadD()
	regE := tui.gameboy.Reg.ReadE()
	regH := tui.gameboy.Reg.ReadH()
	regL := tui.gameboy.Reg.ReadL()

	tui.mainPage.tab1.SetCell(0, 0, tview.NewTableCell(fmt.Sprintf(
		"[red]A[blue]F[-]  [red]%08b[-][blue]%08b  [red]%#02x[blue]%02x[-]", regA, regF, regA, regF)).
		SetAlign(tview.AlignCenter).SetExpansion(1))

	tui.mainPage.tab1.SetCell(0, 1, tview.NewTableCell(fmt.Sprintf(
		"[red]B[blue]C[-]  [red]%08b[-][blue]%08b  [red]%#02x[blue]%02x[-]", regB, regC, regB, regC)).
		SetAlign(tview.AlignCenter).SetExpansion(1))

	tui.mainPage.tab1.SetCell(1, 0, tview.NewTableCell(fmt.Sprintf(
		"[red]D[blue]E[-]  [red]%08b[-][blue]%08b  [red]%#02x[blue]%02x[-]", regD, regE, regD, regE)).
		SetAlign(tview.AlignCenter))

	tui.mainPage.tab1.SetCell(1, 1, tview.NewTableCell(fmt.Sprintf(
		"[red]H[blue]L[-]  [red]%08b[-][blue]%08b  [red]%#02x[blue]%02x[-]", regH, regL, regH, regL)).
		SetAlign(tview.AlignCenter))

	sp := tui.gameboy.Reg.ReadSP()
	pc := tui.gameboy.Reg.ReadPC()
	ir := tui.gameboy.Reg.IR
	ie := tui.gameboy.ReadInterruptEnable()
	iflag := tui.gameboy.ReadInterruptFlag()
	clock := tui.gameboy.Timer.SystemClock
	tui.mainPage.tab2.SetCell(0, 0, tview.NewTableCell(fmt.Sprintf("SP  %016b  %#04x", sp, sp)).SetAlign(tview.AlignCenter).SetExpansion(1))
	// SetBackgroundColor(tcell.NewHexColor((0x27 << 16) | (0xBE << 8) | 0xF5))

	tui.mainPage.tab2.SetCell(0, 1, tview.NewTableCell(fmt.Sprintf("PC  %016b  %#04x", pc, pc)).SetAlign(tview.AlignCenter).SetExpansion(1).
		SetTextColor(tcell.ColorBlack).
		SetBackgroundColor(tcell.NewHexColor((0x48<<16)|(0x9C<<8)|0xC5)))

	tui.mainPage.tab2.SetCell(1, 0, tview.NewTableCell(fmt.Sprintf("IE  %08b", ie)).SetAlign(tview.AlignCenter).SetExpansion(1))
	tui.mainPage.tab2.SetCell(1, 1, tview.NewTableCell(fmt.Sprintf("IF  %08b", iflag)).SetAlign(tview.AlignCenter).SetExpansion(1))

	tui.mainPage.tab2.SetCell(2, 0, tview.NewTableCell(fmt.Sprintf("IR  %08b  %#02x", ir, ir)).SetAlign(tview.AlignCenter).SetExpansion(1))
	tui.mainPage.tab2.SetCell(3, 0, tview.NewTableCell(fmt.Sprintf("Clock: %d", clock)).SetAlign(tview.AlignCenter).SetExpansion(1))

}

// newTui returns a new tview application for the terminal UI
func NewTui(gb *gameboy.GameBoy) *Tui {
	// Create base TUI vars
	var app = tview.NewApplication()
	var pages = tview.NewPages()

	tui := &Tui{
		app:         app,
		pages:       pages,
		gameboy:     gb,
		state:       State{},
		breakpoints: map[uint16]struct{}{},
	}

	mainPage := createMainPage(tui)
	tui.mainPage = mainPage

	menuPage := createMenuPage(tui)
	tui.menuPage = menuPage

	debugPage := createDebugPage(tui)
	tui.debugPage = debugPage

	toggleBreakpointpage := createToggleBreakpointPage(tui)
	tui.toggleBreakpointPage = toggleBreakpointpage

	loadCartridgePage := createLoadCartridgePage(tui)
	tui.loadCartridgePage = loadCartridgePage

	setProgramCounterPage := createSetProgramCounterAtMemoryAddress(tui)
	tui.setProgramCounterPage = setProgramCounterPage

	pages.AddPage(MAIN_PAGE, mainPage.page, true, true)
	pages.AddPage(MENU_PAGE, menuPage.page, true, false)
	pages.AddPage(DEBUG_PAGE, debugPage.page, true, false)
	pages.AddPage(TOGGLE_BREAKPOINT_PAGE, toggleBreakpointpage.page, true, false)
	pages.AddPage(LOAD_CARTRIDGE_PAGE, loadCartridgePage.page, true, false)
	pages.AddPage(SET_PROGRAM_COUNTER_MEMORY_ADDRESS_PAGE, setProgramCounterPage.page, true, false)

	tui.UpdateRAMView()
	tui.UpdateRegisterTables()

	return tui
}

func (t *Tui) ExecuteInstruction(updateViews bool) {
	t.gameboy.ExecuteInstruction()

	if updateViews {
		t.UpdateRAMView()
		t.UpdateRegisterTables()
	}
}

func (t *Tui) ContinueExecution() {
	for {
		_, isBreakpoint := t.breakpoints[t.gameboy.Reg.PC]
		if isBreakpoint {
			return
		}
		t.ExecuteInstruction(false)
	}
}

func (t *Tui) Run() {
	if err := t.app.SetRoot(t.pages, true).
		// SetFocus(t.instrField).
		EnableMouse(true).Run(); err != nil {
		panic(err)
	}
}
