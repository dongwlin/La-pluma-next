package maa

type Win32ScreencapMethod uint32

const (
	Win32ScreencapNone                 Win32ScreencapMethod = 0
	Win32ScreencapGDI                  Win32ScreencapMethod = 1
	Win32ScreencapFramePool            Win32ScreencapMethod = 1 << 1
	Win32ScreencapDXGIDesktopDup       Win32ScreencapMethod = 1 << 2
	Win32ScreencapDXGIDesktopDupWindow Win32ScreencapMethod = 1 << 3
	Win32ScreencapPrintWindow          Win32ScreencapMethod = 1 << 4
	Win32ScreencapScreenDC             Win32ScreencapMethod = 1 << 5
)

type Win32InputMethod uint32

const (
	Win32InputNone                     Win32InputMethod = 0
	Win32InputSeize                    Win32InputMethod = 1
	Win32InputSendMessage              Win32InputMethod = 1 << 1
	Win32InputPostMessage              Win32InputMethod = 1 << 2
	Win32InputLegacyEvent              Win32InputMethod = 1 << 3
	Win32InputPostThreadMessage        Win32InputMethod = 1 << 4
	Win32InputSendMessageWithCursorPos Win32InputMethod = 1 << 5
	Win32InputPostMessageWithCursorPos Win32InputMethod = 1 << 6
	Win32InputSendMessageWithWindowPos Win32InputMethod = 1 << 7
	Win32InputPostMessageWithWindowPos Win32InputMethod = 1 << 8
	Win32InputInterception             Win32InputMethod = 1 << 9
	Win32InputAnchoredTouch            Win32InputMethod = 1 << 10
)

// WindowConfig selects the Win32 screenshot and input methods for
// Session.AttachWindow.
type WindowConfig struct {
	Screencap Win32ScreencapMethod
	Mouse     Win32InputMethod
	Keyboard  Win32InputMethod
}
