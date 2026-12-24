// SPDX-License-Identifier: GPL-3.0-only
// windows.go: Windows-only parts: Recycle Bin, one copy running, the browser window, Save window, file rights.
package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	shell32          = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOpW    = shell32.NewProc("SHFileOperationW")
	user32           = windows.NewLazySystemDLL("user32.dll")
	procMessageBoxW  = user32.NewProc("MessageBoxW")
	procAllowSetFore = user32.NewProc("AllowSetForegroundWindow")
)

// SHFILEOPSTRUCTW (64-bit layout).
type shFileOp struct {
	hwnd          uintptr
	wFunc         uint32
	pFrom         *uint16
	pTo           *uint16
	fFlags        uint16
	aborted       int32
	nameMappings  uintptr
	progressTitle *uint16
}

// recycle moves files and folders to the Windows Recycle Bin. Windows warns first if one can't go there.
func recycle(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	var buf []uint16
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return say("problem.folderNotUsable")
		}
		u, err := windows.UTF16FromString(filepath.Clean(p))
		if err != nil {
			return err
		}
		buf = append(buf, u...) // ends with its own zero
	}
	buf = append(buf, 0)
	const (
		foDelete          = 3
		fofSilent         = 0x4
		fofNoConfirmation = 0x10
		fofAllowUndo      = 0x40
		fofNoErrorUI      = 0x400
		fofWantNukeWarn   = 0x4000
	)
	op := shFileOp{wFunc: foDelete, pFrom: &buf[0], fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarn}
	r, _, _ := procSHFileOpW.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return say("problem.recycleFailed", "code", itoa(int(r)))
	}
	if op.aborted != 0 {
		return say("problem.recycleStopped")
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

// singleInstance: true when this is the only copy running for this user.
func singleInstance() (bool, windows.Handle) {
	name, _ := windows.UTF16PtrFromString(`Local\DataManagerForClaude-` + userTag())
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return false, h
	}
	return err == nil, h
}

func userTag() string {
	u := os.Getenv("USERNAME")
	return pathID(u)
}

// browserExe: the default browser's program, when it can show a page as an app window (Chromium-based).
func browserExe() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	prog, _, err := k.GetStringValue("ProgId")
	k.Close()
	if err != nil || prog == "" || strings.ContainsAny(prog, `\/`) {
		return ""
	}
	k2, err := registry.OpenKey(registry.CLASSES_ROOT, prog+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	cmd, _, err := k2.GetStringValue("")
	k2.Close()
	if err != nil {
		return ""
	}
	exe := cmd
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i > 0 {
			exe = cmd[1 : i+1]
		}
	} else if i := strings.Index(strings.ToLower(cmd), ".exe"); i > 0 {
		exe = cmd[:i+4]
	}
	switch strings.ToLower(filepath.Base(exe)) {
	case "chrome.exe", "msedge.exe", "brave.exe", "vivaldi.exe", "opera.exe", "chromium.exe", "thorium.exe":
		if isFile(exe) {
			return exe
		}
	}
	return ""
}

// openWindow shows the program: its own app window when the browser can, else a normal tab.
func openWindow(url string, appWindow bool) {
	procAllowSetFore.Call(uintptr(0xFFFFFFFF)) // ASFW_ANY: let the browser come to the front
	if appWindow {
		if exe := browserExe(); exe != "" {
			c := exec.Command(exe, "--app="+url, "--new-window")
			if c.Start() == nil {
				go c.Wait()
				return
			}
		}
	}
	u, _ := windows.UTF16PtrFromString(url)
	verb, _ := windows.UTF16PtrFromString("open")
	windows.ShellExecute(0, verb, u, nil, nil, windows.SW_SHOWNORMAL)
}

// makePrivate lets only this account (and Windows itself) open the file, wherever it is kept.
func makePrivate(path string) error {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + tu.User.Sid.String() + ")(A;;FA;;;SY)")
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// reveal shows a file selected in File Explorer.
func reveal(path string) {
	exe := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	c := exec.Command(exe)
	// File Explorer reads "/select," itself and needs the path in quotes after it; Go's usual quoting puts the quotes
	// around the whole argument, and then Explorer opens Documents instead (a path with spaces).
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + exe + `" /select,"` + path + `"`}
	c.Start()
	go c.Wait()
}

var (
	comdlg32                 = windows.NewLazySystemDLL("comdlg32.dll")
	procGetSaveFileNameW     = comdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")
	procGetForegroundWindow  = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadPID   = user32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput    = user32.NewProc("AttachThreadInput")
)

// OPENFILENAMEW (64-bit layout).
type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExt       uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

// saveDialog shows the Windows "Save as" window for a zip, starting in dir with name filled in. It returns the chosen
// file, or ok=false when the user cancels.
func saveDialog(dir, name string) (string, bool, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	buf := make([]uint16, 32768)
	copy(buf, utf16.Encode([]rune(name)))
	filter := utf16.Encode([]rune(tr("saveWindow.zipFiles") + " (*.zip)\x00*.zip\x00\x00"))
	heading := tr("saveWindow.title")
	title, _ := windows.UTF16PtrFromString(heading)
	ext, _ := windows.UTF16PtrFromString("zip")
	initial, _ := windows.UTF16PtrFromString(dir)
	const (
		ofnOverwritePrompt  = 0x2
		ofnHideReadOnly     = 0x4
		ofnNoChangeDir      = 0x8
		ofnPathMustExist    = 0x800
		ofnNoReadOnlyReturn = 0x8000
		ofnExplorer         = 0x80000
		ofnDontAddToRecent  = 0x2000000
	)
	ofn := openFileName{file: &buf[0], maxFile: uint32(len(buf)), filter: &filter[0], filterIndex: 1, title: title, defExt: ext,
		initialDir: initial, flags: ofnOverwritePrompt | ofnHideReadOnly | ofnNoChangeDir | ofnPathMustExist | ofnNoReadOnlyReturn |
			ofnExplorer | ofnDontAddToRecent}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	// The program's own window has the focus (Export was just clicked there). Sharing its input for a moment lets the
	// Save window come up in front of it instead of behind.
	if fg, _, _ := procGetForegroundWindow.Call(); fg != 0 {
		if tid, _, _ := procGetWindowThreadPID.Call(fg, 0); tid != 0 && uint32(tid) != windows.GetCurrentThreadId() {
			me := uintptr(windows.GetCurrentThreadId())
			procAttachThreadInput.Call(me, tid, 1)
			defer procAttachThreadInput.Call(me, tid, 0)
		}
	}
	// Windows may still open it behind other windows: once it is there, it is brought to the front.
	done := make(chan struct{})
	defer close(done)
	go bringToFront(windows.GetCurrentThreadId(), heading, done)
	r, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		if code, _, _ := procCommDlgExtendedError.Call(); code != 0 {
			return "", false, say("problem.saveWindowFailed", "code", itoa(int(code)))
		}
		return "", false, nil
	}
	return windows.UTF16ToString(buf), true, nil
}

var (
	procEnumThreadWindows = user32.NewProc("EnumThreadWindows")
	procGetWindowTextW    = user32.NewProc("GetWindowTextW")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procSetForegroundWin  = user32.NewProc("SetForegroundWindow")
)

// The window being looked for (one Save window at a time). Windows allows only a limited number of callbacks, so
// there is one, made once.
var (
	frontTitle string
	frontFound uintptr
	frontCB    = windows.NewCallback(func(h, _ uintptr) uintptr {
		buf := make([]uint16, 128)
		procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if v, _, _ := procIsWindowVisible.Call(h); v != 0 && windows.UTF16ToString(buf) == frontTitle {
			frontFound = h
			return 0
		}
		return 1
	})
)

// bringToFront waits (up to 3 seconds) for the window with this title on thread tid, then puts it in front.
func bringToFront(tid uint32, title string, done <-chan struct{}) {
	frontTitle, frontFound = title, 0
	for i := 0; i < 60; i++ {
		select {
		case <-done:
			return
		case <-time.After(50 * time.Millisecond):
		}
		procEnumThreadWindows.Call(uintptr(tid), frontCB, 0)
		if found := frontFound; found != 0 {
			const swpNoSize, swpNoMove, swpShow = 0x1, 0x2, 0x40
			top, notTop := ^uintptr(0), ^uintptr(1) // HWND_TOPMOST (-1), HWND_NOTOPMOST (-2)
			procSetWindowPos.Call(found, top, 0, 0, 0, 0, swpNoSize|swpNoMove|swpShow)
			procSetWindowPos.Call(found, notTop, 0, 0, 0, 0, swpNoSize|swpNoMove|swpShow)
			procSetForegroundWin.Call(found)
			return
		}
	}
}

// windowsLanguages: the display languages of this account, the preferred one first (like sv-SE).
func windowsLanguages() []string {
	list, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return list
}

func messageBox(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("Data Manager for Claude")
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40)
}
