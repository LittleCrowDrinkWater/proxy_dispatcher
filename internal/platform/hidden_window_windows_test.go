package platform

import "testing"

func TestWindowNameCanBeUsedAgain(test *testing.T) {
	const name = "proxy_dispatcher_test_window"
	ignore := func(_, _, _, _ uintptr) (uintptr, bool) { return 0, false }
	for range 3 {
		window, err := openHiddenWindow(name, func(window, message, first, second uintptr) (uintptr, bool) {
			if message == messageTray {
				return first + 1, true
			}
			return 0, false
		})
		if err != nil {
			test.Fatal(err)
		}
		if answer, _, _ := sendMessage.Call(window.handle, messageTray, 41, 0); answer != 42 {
			test.Errorf("the window does not handle messages, got %d", answer)
		}
		if _, err := openHiddenWindow(name, ignore); err == nil {
			test.Error("two windows must not share a name")
		}
		window.close()
	}
}

func TestConnectedAdaptersContainTheDefaultOne(test *testing.T) {
	adapter, err := FindDefaultAdapter()
	if err != nil || adapter.IsVirtual {
		test.Skip("the default route does not use a physical adapter")
	}
	adapters, err := ConnectedAdapters()
	if err != nil {
		test.Fatal(err)
	}
	for _, name := range adapters {
		if name == adapter.Name {
			return
		}
	}
	test.Errorf("%q is missing in %q", adapter.Name, adapters)
}
