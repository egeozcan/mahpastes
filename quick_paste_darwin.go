//go:build darwin && cgo

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework AppKit -framework WebKit -framework ApplicationServices
#include <stdlib.h>
char *qpCapture(int shortcut);
void qpShow(const char *html, const char *info, int session);
void qpClose(void);
void qpReply(void *reply, const char *value, const char *error);
int qpFocused(void);
unsigned long qpRevision(void);
int qpHeld(void);
int qpSend(unsigned long revision, int key);
void qpNotice(const char *message);
*/
import "C"

import (
	_ "embed"
	"encoding/json"
	"log"
	"sync/atomic"
	"unsafe"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/globalshortcut"
)

//go:embed frontend/js/paste-as.js
var pasteAsScript string

//go:embed frontend/js/quick-paste.js
var quickPickerScript string

//go:embed frontend/css/quick-paste.css
var quickPickerStyle string

// Each macOS writer calls clearContents exactly once. That operation
// increments changeCount, setting data for its owner does not. Predict the
// revision before the write so an intervening external copy always fails shut.
func publishQuickPaste(clip coreapp.QuickPasteClip, data []byte, path string, direct bool) (uint64, error) {
	if !direct {
		return 0, writeQuickPaste(clip, data, path)
	}
	rev := uint64(C.qpRevision()) + 1
	return rev, writeQuickPaste(clip, data, path)
}

// This webview has no Wails runtime, external resources or navigation.
var macQuickPaste atomic.Pointer[QuickPasteService]

func (s *QuickPasteService) platformHost(shortcut bool) quickHost {
	macQuickPaste.Store(s)
	var direct C.int
	if shortcut {
		direct = 1
	}
	details := C.qpCapture(direct)
	defer C.free(unsafe.Pointer(details))
	var host quickHost
	if err := json.Unmarshal([]byte(C.GoString(details)), &host.info); err != nil {
		log.Printf("Quick Paste destination: %v", err)
		host.info = QuickPasteInfo{}
	}
	host.show = func(info QuickPasteInfo) {
		doc := C.CString(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:"><style>` + quickPickerStyle + `</style></head><body><script>` + pasteAsScript + quickPickerScript + `</script></body></html>`)
		defer C.free(unsafe.Pointer(doc))
		raw, err := json.Marshal(info)
		if err != nil {
			log.Printf("Quick Paste panel: %v", err)
			go s.Request(QuickPasteRequest{Session: info.Session, Action: "cancel"})
			return
		}
		args := C.CString(string(raw))
		defer C.free(unsafe.Pointer(args))
		C.qpShow(doc, args, C.int(info.Session))
	}
	host.focused = func() bool { return C.qpFocused() != 0 }
	host.close = func(bool) { C.qpClose() }
	if host.info.Target != "" {
		host.paste = &quickPasteTarget{
			revision: func() uint64 { return uint64(C.qpRevision()) },
			held:     func() bool { return C.qpHeld() != 0 },
			send: func(revision uint64) bool {
				return C.qpSend(C.ulong(revision), C.int(globalshortcut.PasteKeyCode())) != 0
			},
			notice: func(message string) {
				text := C.CString(message)
				defer C.free(unsafe.Pointer(text))
				C.qpNotice(text)
			},
		}
	}
	return host
}

//export goQuickPasteRequest
func goQuickPasteRequest(body *C.char, reply unsafe.Pointer) {
	raw := C.GoString(body)
	go func() {
		var req QuickPasteRequest
		var response QuickPasteResponse
		err := json.Unmarshal([]byte(raw), &req)
		if err == nil {
			response, err = macQuickPaste.Load().Request(req)
		}
		b, marshalErr := json.Marshal(response)
		if marshalErr != nil {
			err = marshalErr
		}
		value := C.CString(string(b))
		defer C.free(unsafe.Pointer(value))
		var failure *C.char
		if err != nil {
			failure = C.CString(err.Error())
			defer C.free(unsafe.Pointer(failure))
		}
		C.qpReply(reply, value, failure)
	}()
}

//export goQuickPasteBlur
func goQuickPasteBlur(session C.int) {
	go macQuickPaste.Load().Request(QuickPasteRequest{Session: int(session), Action: "blur"})
}
