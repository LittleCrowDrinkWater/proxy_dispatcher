package elevation

import (
	"bytes"
	"debug/pe"
	"os"
	"testing"
)

func TestProgramIsMarkedAsWindowless(test *testing.T) {
	program, err := os.ReadFile(os.Args[0])
	if err != nil {
		test.Fatal(err)
	}
	if err := makeWindowless(program); err != nil {
		test.Fatal(err)
	}
	parsed, err := pe.NewFile(bytes.NewReader(program))
	if err != nil {
		test.Fatal(err)
	}
	if header := parsed.OptionalHeader.(*pe.OptionalHeader64); header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI {
		test.Errorf("unexpected subsystem %d", header.Subsystem)
	}
	for _, broken := range [][]byte{nil, []byte("MZ"), make([]byte, 4096)} {
		if makeWindowless(broken) == nil {
			test.Error("a file that is not a program must be refused")
		}
	}
}
