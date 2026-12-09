package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type DebugPage struct {
	page *tview.Flex
}

func createDebugPage(tui *Tui) DebugPage {
	var page = tview.NewFlex().SetDirection(tview.FlexRow)
	var debugText = `(x) Execute: let program run indefinitely
(b) Breakpoint set: run until IR = breakpoint `

	var debugPage = DebugPage{page: page}

	// Set up of debug page
	debugTextBox := tview.NewTextView()
	debugTextBox.SetBorder(true)
	debugTextBox.SetText(debugText)

	debugRow := tview.NewFlex().SetDirection(tview.FlexColumn)
	debugRow.AddItem(nil, 0, 1, false).
		AddItem(debugTextBox, 0, 4, false).
		AddItem(nil, 0, 1, false)

	page.AddItem(nil, 0, 1, false).
		AddItem(debugRow, 0, 4, true).
		AddItem(nil, 0, 1, false)

	page.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if (event.Key() == tcell.KeyESC || event.Rune() == 'd') && tui.state.debugOpen {
			tui.state.debugOpen = false
			tui.pages.HidePage(DEBUG_PAGE)
			tui.app.SetFocus(*tui.state.previousFocus)
		}
		if !tui.state.debugOpen {
			return event
		}

		switch r := event.Rune(); r {
		case 'b': // Toggle Breakpoint
			tui.toggleBreakpointPage.inputBox.SetText("")
			tui.pages.ShowPage(TOGGLE_BREAKPOINT_PAGE).SendToFront(TOGGLE_BREAKPOINT_PAGE)
			tui.pages.HidePage(DEBUG_PAGE)
			tui.state.debugOpen = false
			tui.app.SetFocus(tui.toggleBreakpointPage.inputBox)
		case 'x': // Run program
			tui.pages.ShowPage(MAIN_PAGE).SendToFront(MAIN_PAGE)
			tui.pages.HidePage(DEBUG_PAGE)
			tui.state.debugOpen = false
			tui.app.SetFocus(*tui.state.previousFocus)
			tui.UpdateRAMView()
			tui.UpdateRegisterTables()

			tui.ContinueExecution()
		}
		return event
	})

	// 	// debug page user interaction
	// 	debugPage.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
	// 	    // Closing the debug without doing anything
	// 		if (event.Key() == tcell.KeyESC || event.Rune() == 'm') && state.debugOpen {
	// 			state.debugOpen = false
	// 			pages.HidePage(DEBUG_PAGE)
	// 			app.SetFocus(*state.previousFocus)
	// 			return event
	// 		}
	//
	// 		// If debug is closed or we are executing instructions, nothing else to do
	// 		if !state.debugOpen || state.executingInstructions {
	// 		    return event
	// 		}
	//
	// 		switch r := event.Rune(): r {
	// 		case 'f':
	// 		}
	// 	})

	return debugPage
}
