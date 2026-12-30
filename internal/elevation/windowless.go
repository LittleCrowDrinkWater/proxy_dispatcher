package elevation

import (
	"encoding/binary"
	"errors"
)

const (
	headerOffsetPosition = 0x3C
	subsystemPosition    = 0x5C
	subsystemWindow      = 2
	subsystemConsole     = 3
)

// makeWindowless 把可执行文件标记为窗口程序，由计划任务启动时才不会弹出控制台窗口。
func makeWindowless(program []byte) error {
	if len(program) < headerOffsetPosition+4 {
		return errors.New("the executable is incomplete")
	}
	header := int(binary.LittleEndian.Uint32(program[headerOffsetPosition:]))
	if header < 0 || len(program) < header+subsystemPosition+2 || string(program[header:header+4]) != "PE\x00\x00" {
		return errors.New("the executable has an unknown format")
	}
	subsystem := program[header+subsystemPosition:]
	if current := binary.LittleEndian.Uint16(subsystem); current != subsystemConsole && current != subsystemWindow {
		return errors.New("the executable has an unknown subsystem")
	}
	binary.LittleEndian.PutUint16(subsystem, subsystemWindow)
	return nil
}
