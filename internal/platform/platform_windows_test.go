package platform

import (
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListeningProcessNamesFindsThisProcess(test *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		test.Fatal(err)
	}
	for _, address := range []string{"127.0.0.1:0", "[::1]:0"} {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			test.Fatal(err)
		}
		port := listener.Addr().(*net.TCPAddr).Port
		names, err := ListeningProcessNames(port)
		if err != nil || !slices.Equal(names, []string{filepath.Base(executable)}) {
			test.Errorf("%s: unexpected processes %v, error %v", address, names, err)
		}
		listener.Close()
		if names, err = ListeningProcessNames(port); err != nil || len(names) != 0 {
			test.Errorf("%s: expected no process after closing, got %v, error %v", address, names, err)
		}
	}
}

func TestProcessCreationTimeIsStable(test *testing.T) {
	first, err := ProcessCreationTime(os.Getpid())
	if err != nil || first == 0 {
		test.Fatalf("unexpected creation time %d, error %v", first, err)
	}
	if second, _ := ProcessCreationTime(os.Getpid()); second != first {
		test.Fatal("creation time changed between calls")
	}
}

func TestLockIsExclusiveUntilReleased(test *testing.T) {
	path := filepath.Join(test.TempDir(), "instance.lock")
	lock, err := AcquireLock(path)
	if err != nil {
		test.Fatal(err)
	}
	if _, err := AcquireLock(path); err == nil {
		test.Fatal("expected the second lock to fail")
	}
	lock.Close()
	released, err := AcquireLock(path)
	if err != nil {
		test.Fatal(err)
	}
	released.Close()
}
