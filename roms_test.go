package main

// DISCLAIMER: this specific file was generated with AI for quick testing of each test rom

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yaboy/gameboy"
)

func TestBlarggROMs(t *testing.T) {
	const root = "testroms"

	var roms []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(path), ".gb") {
			roms = append(roms, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(roms) == 0 {
		t.Fatalf("no .gb ROMs found in %s", root)
	}

	for _, path := range roms {
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			runBlarggROM(t, path)
		})
	}
}

func runBlarggROM(t *testing.T, path string) {
	t.Helper()

	rom, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(rom) > 0x8000 {
		t.Fatalf("ROM is %d bytes and needs cartridge mapping", len(rom))
	}

	gb := gameboy.NewGameBoy()
	copy(gb.RAM[:0x8000], rom)

	const maxInstructions = 10_000_000
	for step := 0; step < maxInstructions; step++ {
		previousLen := gb.TestBuffer.Len()
		gb.ExecuteInstruction()

		if gb.InvalidOpcodeReached {
			t.Fatalf("invalid opcode near PC %#04x\nSerial output:\n%s",
				gb.Reg.ReadPC(), gb.TestBuffer.String())
		}

		if gb.TestBuffer.Len() == previousLen {
			continue
		}

		output := gb.TestBuffer.String()
		if !strings.HasSuffix(output, "\n") {
			continue
		}

		lastLine := strings.TrimSpace(output)
		if i := strings.LastIndexByte(lastLine, '\n'); i >= 0 {
			lastLine = strings.TrimSpace(lastLine[i+1:])
		}

		switch {
		case lastLine == "Passed":
			t.Logf("Serial output:\n%s", output)
			return
		case lastLine == "Failed" || strings.HasPrefix(lastLine, "Failed #"):
			t.Fatalf("ROM reported failure\nSerial output:\n%s", output)
		}
	}

	t.Fatalf("no result after %d instructions (PC %#04x)\nSerial output:\n%s",
		maxInstructions, gb.Reg.ReadPC(), gb.TestBuffer.String())
}
