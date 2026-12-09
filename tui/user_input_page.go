package tui

import (
	"strconv"
	"yaboy/decompiler"
	enc "yaboy/encoder"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type LoadCartridgePage struct {
	page         *tview.Flex
	inputBox     *tview.InputField
	opcodes      []uint8
	instructions []string
	lengths      []uint8
}

type SetProgramCounterAtMemoryAddressPage struct {
	page          *tview.Flex
	inputBox      *tview.InputField
	memoryAddress uint16
}

type ToggleBreakpointPage struct {
	page     *tview.Flex
	inputBox *tview.InputField
}

// loadBinaryInstructions loads a binary file containing instructions. Returns a slice of string.
func loadBinaryInstructions(path string) ([]uint8, []string, []uint8) {
	opcodes, err := enc.ReadBinaryFile(path)
	if err != nil {
		panic(err)
	}
	instructions, lengths, err := decompiler.DecodeBytes(opcodes)
	if err != nil {
		panic(err)
	}
	return opcodes, instructions, lengths

}

func createLoadCartridgePage(tui *Tui) LoadCartridgePage {
	inputBox := tview.NewInputField().
		SetLabel("Enter file name: ").
		SetFieldWidth(0).
		SetFieldBackgroundColor(tcell.ColorDarkGrey).
		SetFieldTextColor(tcell.ColorBlack)
	inputBox.SetBorder(true).SetTitle("Import Binary Instructions from File")

	inputBoxRow := tview.NewFlex().SetDirection(tview.FlexColumn)
	inputBoxRow.AddItem(nil, 0, 1, false).
		AddItem(inputBox, 0, 1, true).
		AddItem(nil, 0, 1, false)

	page := tview.NewFlex().SetDirection(tview.FlexRow)
	page.AddItem(nil, 0, 1, false).
		AddItem(inputBoxRow, 0, 1, true).
		AddItem(nil, 0, 1, false)

	inputPage := LoadCartridgePage{
		page:     page,
		inputBox: inputBox,
	}

	inputBox.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			value := inputBox.GetText()
			tui.pages.HidePage(LOAD_CARTRIDGE_PAGE)
			tui.app.SetFocus(*tui.state.previousFocus)

			opcodes, _, _ := loadBinaryInstructions(value)

			if len(opcodes) > len(tui.gameboy.RAM) {

				inputBox.SetPlaceholder("no space!")
				return

			}

			inputBox.SetPlaceholder("")
			tui.pages.HidePage(INPUT_MEMORY_ADDRESS_PAGE)
			tui.app.SetFocus(*tui.state.previousFocus)

			for i, opcode := range opcodes {
				tui.gameboy.RAM[uint16(i)] = opcode
			}

			tui.UpdateRAMView()

		} else if key == tcell.KeyESC {
			tui.pages.HidePage(IMPORT_BINARY_INSTRUCTIONS_PAGE)
			tui.app.SetFocus(*tui.state.previousFocus)
		} else {
			return
		}
		if key != tcell.KeyEnter && key != tcell.KeyEsc {
			return
		}
	})

	return inputPage
}

func createSetProgramCounterAtMemoryAddress(tui *Tui) SetProgramCounterAtMemoryAddressPage {
	inputBox := tview.NewInputField().
		SetLabel("Enter address in 0xXXXX format: ").
		SetFieldWidth(0).
		SetFieldBackgroundColor(tcell.ColorDarkGrey).
		SetFieldTextColor(tcell.ColorBlack)
	inputBox.SetBorder(true).SetTitle("Set Stack Pointer memory address")

	inputBoxRow := tview.NewFlex().SetDirection(tview.FlexColumn)
	inputBoxRow.AddItem(nil, 0, 1, false).AddItem(inputBox, 0, 1, true).AddItem(nil, 0, 1, false)

	page := tview.NewFlex().SetDirection(tview.FlexRow)
	page.AddItem(nil, 0, 1, false).AddItem(inputBoxRow, 0, 1, true).AddItem(nil, 0, 1, false)

	setPCPage := SetProgramCounterAtMemoryAddressPage{
		page:     page,
		inputBox: inputBox,
	}

	inputBox.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			value := inputBox.GetText()
			bigaddress, err := strconv.ParseUint(value, 0, 16)
			if err != nil {
				panic(err)
			}
			address := uint16(bigaddress)

			tui.pages.HidePage(SET_PROGRAM_COUNTER_MEMORY_ADDRESS_PAGE)
			tui.app.SetFocus(*tui.state.previousFocus)

			tui.gameboy.Reg.WritePC(address)
			tui.UpdateRegisterTables()
			tui.UpdateRAMView()
		}
	})

	return setPCPage

}

func createToggleBreakpointPage(tui *Tui) ToggleBreakpointPage {
	inputBox := tview.NewInputField().
		SetLabel("Enter breakpoint address: ").
		SetFieldWidth(0).
		SetFieldBackgroundColor(tcell.ColorDarkGrey).
		SetFieldTextColor(tcell.ColorBlack)
	inputBox.SetBorder(true).SetTitle("Toggle breakpoint at address")

	inputBoxRow := tview.NewFlex().SetDirection(tview.FlexColumn)
	inputBoxRow.AddItem(nil, 0, 1, false).
		AddItem(inputBox, 0, 1, true).
		AddItem(nil, 0, 1, false)

	page := tview.NewFlex().SetDirection(tview.FlexRow)
	page.AddItem(nil, 0, 1, false).
		AddItem(inputBoxRow, 0, 1, true).
		AddItem(nil, 0, 1, false)

	inputPage := ToggleBreakpointPage{
		page:     page,
		inputBox: inputBox,
	}
	inputBox.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			value := inputBox.GetText()
			bigaddress, err := strconv.ParseUint(value, 0, 16)
			if err != nil {
				panic(err)
			}

			address := uint16(bigaddress)

			if _, ok := tui.breakpoints[address]; ok {
				delete(tui.breakpoints, address)
			} else {
				tui.breakpoints[address] = struct{}{}
			}

			tui.pages.HidePage(TOGGLE_BREAKPOINT_PAGE)
			tui.app.SetFocus(*tui.state.previousFocus)

			tui.UpdateRegisterTables()
			tui.UpdateRAMView()

		}
	})

	return inputPage
}
