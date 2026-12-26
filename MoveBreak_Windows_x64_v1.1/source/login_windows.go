//go:build windows && amd64

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// A normal, visible shortcut in the current user's Windows Startup folder.
// Only an explicit toggle calls setLogin. The status check never repairs,
// recreates or removes anything, even if the user moved the application.
const (
	loginShortcut = "MoveBreak.lnk"
	loginComment  = "动一动 · 登录 Windows 后启动坐站提醒 (MoveBreak)"
	loginArgument = "--autostart"
)

var (
	loginOLE       = systemLibrary("ole32.dll")
	startupID      = syscall.GUID{Data1: 0xb97d20bb, Data2: 0xf46a, Data3: 0x4c97, Data4: [8]byte{0xba, 0x10, 0x5e, 0x36, 0x08, 0x43, 0x08, 0x54}}
	shellLinkCLSID = syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	shellLinkWIID  = syscall.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	persistFileIID = syscall.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	unrelatedLink  = errors.New("启动文件夹已有其他同名项目，未改动 MoveBreak.lnk")
)

func loginHRESULT(operation string, hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("%s (0x%08X)", operation, uint32(hr))
	}
	return nil
}

func loginStatus() (bool, error)  { return loginOperation(nil) }
func setLogin(enabled bool) error { _, err := loginOperation(&enabled); return err }

func loginOperation(request *bool) (bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := loginOLE.NewProc("CoInitializeEx").Call(0, 2) // COINIT_APARTMENTTHREADED
	if err := loginHRESULT("初始化快捷方式组件失败", hr); err != nil {
		return false, err
	}
	defer loginOLE.NewProc("CoUninitialize").Call()

	var path *uint16
	var flags uintptr
	if request != nil && *request {
		flags = 0x8000
	} // KF_FLAG_CREATE, only on explicit enable.
	hr, _, _ = shell.NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(&startupID)), flags, 0, uintptr(unsafe.Pointer(&path)))
	if path != nil {
		defer loginOLE.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(path)))
	}
	if err := loginHRESULT("打开当前用户的启动文件夹失败", hr); err != nil {
		if uint32(hr) == 0x80070003 && flags == 0 {
			return false, nil
		}
		return false, err
	}
	if path == nil {
		return false, errors.New("找不到当前用户的启动文件夹")
	}
	n, _, _ := kernel.NewProc("lstrlenW").Call(uintptr(unsafe.Pointer(path)))
	dir := syscall.UTF16ToString(unsafe.Slice(path, n))
	if !filepath.IsAbs(dir) {
		return false, errors.New("无法确认启动文件夹的位置")
	}
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	return loginAt(dir, exe, request)
}

// request == nil is strictly read-only. Parameterizing dir also lets Windows
// integration tests exercise the actual COM code in a disposable test folder.
func loginAt(dir, exe string, request *bool) (bool, error) {
	dest := filepath.Join(dir, loginShortcut)
	before, err := os.Lstat(dest)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if before != nil {
		if !before.Mode().IsRegular() {
			return false, unrelatedLink
		}
		target, err := readLoginLink(dest)
		if err != nil {
			return false, err
		}
		matches := strings.EqualFold(filepath.Clean(target), filepath.Clean(exe))
		if request == nil || (*request && matches) {
			return matches, nil
		}
	} else if request == nil || !*request {
		return false, nil
	}

	// Recheck that the previous entry is unchanged before any delete/replace.
	unchanged := func() bool {
		f, e := os.Lstat(dest)
		return e == nil && f.Mode().IsRegular() && os.SameFile(before, f) && f.Size() == before.Size() && f.ModTime() == before.ModTime()
	}
	if !*request {
		if !unchanged() {
			return false, unrelatedLink
		}
		return false, os.Remove(dest)
	}
	if len(syscall.StringToUTF16(exe)) > syscall.MAX_PATH {
		return false, errors.New("程序路径太长，请移至较短的固定路径后重试")
	}
	temp, err := os.MkdirTemp(dir, "MoveBreak-")
	if err != nil {
		return false, err
	}
	defer os.Remove(temp)
	candidate := filepath.Join(temp, loginShortcut)
	defer os.Remove(candidate)
	if err := writeLoginLink(candidate, exe); err != nil {
		return false, err
	}
	target, err := readLoginLink(candidate)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(filepath.Clean(target), filepath.Clean(exe)) {
		return false, errors.New("快捷方式的目标路径不匹配")
	}
	if before == nil {
		// MoveFile fails instead of replacing a newly created same-name entry.
		err = syscall.MoveFile(u(candidate), u(dest))
	} else {
		if !unchanged() {
			return false, unrelatedLink
		}
		err = os.Rename(candidate, dest)
	}
	return err == nil, err
}

// Native IShellLinkW and IPersistFile vtables, including their base interfaces.
type loginLinkMethods struct {
	query, addRef, release, getPath, getIDList, setIDList, getDescription, setDescription uintptr
	getWorkDir, setWorkDir, getArguments, setArguments, getHotkey, setHotkey              uintptr
	getShowCmd, setShowCmd, getIcon, setIcon, setRelPath, resolve, setPath                uintptr
}
type loginFileMethods struct {
	query, addRef, release, getClassID, isDirty, load, save, saveCompleted, getCurFile uintptr
}
type loginLink struct{ v *loginLinkMethods }
type loginFile struct{ v *loginFileMethods }

func withLoginLink(fn func(*loginLink, *loginFile) error) error {
	var link *loginLink
	hr, _, _ := loginOLE.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&shellLinkCLSID)), 0, 1, uintptr(unsafe.Pointer(&shellLinkWIID)), uintptr(unsafe.Pointer(&link)))
	if err := loginHRESULT("创建快捷方式对象失败", hr); err != nil {
		return err
	}
	defer syscall.SyscallN(link.v.release, uintptr(unsafe.Pointer(link)))
	var file *loginFile
	hr, _, _ = syscall.SyscallN(link.v.query, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&persistFileIID)), uintptr(unsafe.Pointer(&file)))
	if err := loginHRESULT("打开快捷方式接口失败", hr); err != nil {
		return err
	}
	defer syscall.SyscallN(file.v.release, uintptr(unsafe.Pointer(file)))
	return fn(link, file)
}

func readLoginLink(path string) (string, error) {
	var target string
	err := withLoginLink(func(link *loginLink, file *loginFile) error {
		hr, _, _ := syscall.SyscallN(file.v.load, uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(u(path))), 0)
		if err := loginHRESULT("无法读取已有快捷方式", hr); err != nil {
			return err
		}
		for _, field := range []struct {
			method uintptr
			want   string
		}{
			{link.v.getDescription, loginComment}, {link.v.getArguments, loginArgument},
		} {
			var text [512]uint16
			hr, _, _ = syscall.SyscallN(field.method, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
			if int32(hr) < 0 || syscall.UTF16ToString(text[:]) != field.want {
				return unrelatedLink
			}
		}
		// Get the raw path without resolving or launching the shortcut target.
		var raw [syscall.MAX_PATH]uint16
		hr, _, _ = syscall.SyscallN(link.v.getPath, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(&raw[0])), uintptr(len(raw)), 0, 4)
		if err := loginHRESULT("读取快捷方式目标失败", hr); err != nil {
			return err
		}
		target = syscall.UTF16ToString(raw[:])
		if target == "" || !filepath.IsAbs(target) {
			return unrelatedLink
		}
		return nil
	})
	return target, err
}
func writeLoginLink(path, exe string) error {
	return withLoginLink(func(link *loginLink, file *loginFile) error {
		for _, field := range []struct {
			method uintptr
			value  string
		}{
			{link.v.setPath, exe}, {link.v.setWorkDir, filepath.Dir(exe)},
			{link.v.setArguments, loginArgument}, {link.v.setDescription, loginComment},
		} {
			hr, _, _ := syscall.SyscallN(field.method, uintptr(unsafe.Pointer(link)), uintptr(unsafe.Pointer(u(field.value))))
			if err := loginHRESULT("配置快捷方式失败", hr); err != nil {
				return err
			}
		}
		hr, _, _ := syscall.SyscallN(file.v.save, uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(u(path))), 1)
		return loginHRESULT("保存快捷方式失败", hr)
	})
}
