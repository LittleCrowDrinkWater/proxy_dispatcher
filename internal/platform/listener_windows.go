package platform

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

const tcpTableOwnerPidListener = 3

type tcpTableLayout struct {
	family        uintptr
	rowSize       int
	addressOffset int
	addressSize   int
	portOffset    int
	ownerOffset   int
}

var tcpTableLayouts = []tcpTableLayout{
	{family: windows.AF_INET, rowSize: 24, addressOffset: 4, addressSize: 4, portOffset: 8, ownerOffset: 20},
	{family: windows.AF_INET6, rowSize: 56, addressOffset: 0, addressSize: 16, portOffset: 20, ownerOffset: 52},
}

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// ListeningProcessNames 返回本机访问指定 TCP 端口时提供服务的可执行文件名，没有进程监听时返回空列表。
//
// 两个进程可以分别监听 127.0.0.1 和 0.0.0.0 的同一端口，此时本机连接由前者处理，所以优先返回前者。
// 进程名取自系统快照而不是打开进程查询，因为 Ninja 的内核以 SYSTEM 身份运行，普通权限打不开它。
func ListeningProcessNames(port int) ([]string, error) {
	var loopbackOwners, otherOwners []uint32
	for _, layout := range tcpTableLayouts {
		loopback, other, err := listenerOwners(layout, port)
		if err != nil {
			return nil, err
		}
		loopbackOwners = append(loopbackOwners, loopback...)
		otherOwners = append(otherOwners, other...)
	}
	if len(loopbackOwners) > 0 {
		return processNames(loopbackOwners)
	}
	if len(otherOwners) > 0 {
		return processNames(otherOwners)
	}
	return nil, nil
}

func listenerOwners(layout tcpTableLayout, port int) (loopback, other []uint32, err error) {
	size := uint32(16 * 1024)
	for range 5 {
		table := make([]byte, size)
		status, _, _ := getExtendedTCPTable.Call(
			uintptr(unsafe.Pointer(&table[0])), uintptr(unsafe.Pointer(&size)), 0,
			layout.family, tcpTableOwnerPidListener, 0)
		if windows.Errno(status) == windows.ERROR_INSUFFICIENT_BUFFER {
			continue
		}
		if status != 0 {
			return nil, nil, fmt.Errorf("query tcp listeners: %w", windows.Errno(status))
		}
		for i := range int(binary.LittleEndian.Uint32(table)) {
			row := table[4+i*layout.rowSize:]
			// 表中的端口是网络字节序，与其余字段不同
			if int(binary.BigEndian.Uint16(row[layout.portOffset:])) != port {
				continue
			}
			owner := binary.LittleEndian.Uint32(row[layout.ownerOffset:])
			address, _ := netip.AddrFromSlice(row[layout.addressOffset:][:layout.addressSize])
			if address.IsLoopback() {
				loopback = append(loopback, owner)
			} else {
				other = append(other, owner)
			}
		}
		return loopback, other, nil
	}
	return nil, nil, errors.New("query tcp listeners: table keeps growing")
}

func processNames(owners []uint32) ([]string, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var names []string
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if slices.Contains(owners, entry.ProcessID) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	return names, nil
}
