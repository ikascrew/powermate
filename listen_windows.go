//go:build windows

package powermate

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// Griffin PowerMate USB identifiers.
const (
	vendorID  = 0x077D
	productID = 0x0410
)

var (
	modhid      = syscall.NewLazyDLL("hid.dll")
	modsetupapi = syscall.NewLazyDLL("setupapi.dll")

	procHidDGetHidGuid                  = modhid.NewProc("HidD_GetHidGuid")
	procHidDGetAttributes               = modhid.NewProc("HidD_GetAttributes")
	procSetupDiGetClassDevsW            = modsetupapi.NewProc("SetupDiGetClassDevsW")
	procSetupDiEnumDeviceInterfaces     = modsetupapi.NewProc("SetupDiEnumDeviceInterfaces")
	procSetupDiGetDeviceInterfaceDetail = modsetupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	procSetupDiDestroyDeviceInfoList    = modsetupapi.NewProc("SetupDiDestroyDeviceInfoList")
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type deviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGuid guid
	flags              uint32
	reserved           uintptr
}

type hiddAttributes struct {
	size          uint32
	vendorID      uint16
	productID     uint16
	versionNumber uint16
}

// Listen locates the PowerMate HID device by its USB vendor/product ID and
// dispatches events to the handler registered via HandleFunc. On Windows
// fname is ignored, so the Linux device path (or "") may be passed for
// portable code.
func Listen(fname string) error {
	path, err := findDevice()
	if err != nil {
		return err
	}
	logf("powermate: found %s", path)

	device, err := openDevice(path, syscall.GENERIC_READ)
	if err != nil {
		return fmt.Errorf("powermate: open %s: %w", path, err)
	}
	defer syscall.CloseHandle(device)
	logf("powermate: opened, reading reports...")

	// HID input report: [report ID (0), button state, rotation delta, ...]
	buf := make([]byte, 64)
	pressed := false
	reports := 0
	for {
		var n uint32
		if err := syscall.ReadFile(device, buf, &n, nil); err != nil {
			return err
		}
		// 最初の数レポートは生バイト列をログに出す(オフセット調査用)
		if reports < 10 {
			reports++
			logf("powermate report(%d): % X", n, buf[:n])
		}
		if n < 3 {
			continue
		}

		rotation := int8(buf[2])
		button := buf[1]&1 == 1

		if rotation != 0 {
			value := Value(Left)
			if rotation > 0 { // clockwise
				value = Right
			}
			if err := handler(Event{Type: Rotation, Value: value}); err != nil {
				return err
			}
		}

		if button != pressed {
			pressed = button
			value := Value(Up)
			if pressed {
				value = Down
			}
			if err := handler(Event{Type: Press, Value: value}); err != nil {
				return err
			}
		} else if button && rotation == 0 {
			// The device only reports on state changes, so a report with
			// no rotation and the button already down means a new press
			// whose release report was lost: synthesize the missed Up,
			// then the Down.
			if err := handler(Event{Type: Press, Value: Up}); err != nil {
				return err
			}
			if err := handler(Event{Type: Press, Value: Down}); err != nil {
				return err
			}
		}
	}
}

func openDevice(path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	return syscall.CreateFile(p, access,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, 0, 0)
}

// findDevice enumerates all present HID interfaces and returns the device
// path of the first one matching the PowerMate vendor/product ID.
func findDevice() (string, error) {
	var hidGUID guid
	procHidDGetHidGuid.Call(uintptr(unsafe.Pointer(&hidGUID)))

	const (
		digcfPresent         = 0x00000002
		digcfDeviceInterface = 0x00000010
	)
	devs, _, callErr := procSetupDiGetClassDevsW.Call(
		uintptr(unsafe.Pointer(&hidGUID)), 0, 0,
		digcfPresent|digcfDeviceInterface)
	if devs == uintptr(syscall.InvalidHandle) {
		return "", fmt.Errorf("powermate: SetupDiGetClassDevs: %v", callErr)
	}
	defer procSetupDiDestroyDeviceInfoList.Call(devs)

	for i := uintptr(0); ; i++ {
		var did deviceInterfaceData
		did.cbSize = uint32(unsafe.Sizeof(did))
		ok, _, _ := procSetupDiEnumDeviceInterfaces.Call(devs, 0,
			uintptr(unsafe.Pointer(&hidGUID)), i, uintptr(unsafe.Pointer(&did)))
		if ok == 0 {
			break
		}

		path, err := interfacePath(devs, &did)
		if err != nil {
			continue
		}
		if isPowerMate(path) {
			return path, nil
		}
	}
	return "", errors.New("powermate: device not found (is the PowerMate plugged in?)")
}

func interfacePath(devs uintptr, did *deviceInterfaceData) (string, error) {
	var needed uint32
	procSetupDiGetDeviceInterfaceDetail.Call(devs,
		uintptr(unsafe.Pointer(did)), 0, 0,
		uintptr(unsafe.Pointer(&needed)), 0)
	if needed < 6 {
		return "", errors.New("powermate: empty interface detail")
	}

	// SP_DEVICE_INTERFACE_DETAIL_DATA_W: uint32 cbSize followed by the
	// NUL-terminated device path (WCHARs, at byte offset 4).
	buf := make([]uint16, (needed+1)/2)
	cbSize := (*uint32)(unsafe.Pointer(&buf[0]))
	if unsafe.Sizeof(uintptr(0)) == 8 {
		*cbSize = 8 // struct padding on 64-bit
	} else {
		*cbSize = 6
	}
	ok, _, callErr := procSetupDiGetDeviceInterfaceDetail.Call(devs,
		uintptr(unsafe.Pointer(did)), uintptr(unsafe.Pointer(&buf[0])),
		uintptr(needed), 0, 0)
	if ok == 0 {
		return "", fmt.Errorf("powermate: SetupDiGetDeviceInterfaceDetail: %v", callErr)
	}
	return syscall.UTF16ToString(buf[2:]), nil
}

func isPowerMate(path string) bool {
	// Access mode 0 is enough to query attributes and avoids conflicts
	// with drivers holding the device open.
	h, err := openDevice(path, 0)
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)

	attrs := hiddAttributes{size: uint32(unsafe.Sizeof(hiddAttributes{}))}
	ok, _, _ := procHidDGetAttributes.Call(uintptr(h), uintptr(unsafe.Pointer(&attrs)))
	return ok != 0 && attrs.vendorID == vendorID && attrs.productID == productID
}
