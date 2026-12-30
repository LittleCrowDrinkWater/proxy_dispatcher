package platform

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// EndChildrenWithThisProcess 让之后启动的子进程随本进程一起结束，本进程被强制结束时也有效。
func EndChildrenWithThisProcess() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create job: %w", err)
	}
	// 不关闭句柄：系统在它关闭时结束作业里的全部进程，要留到本进程退出
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fmt.Errorf("configure job: %w", err)
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		return fmt.Errorf("join job: %w", err)
	}
	return nil
}
