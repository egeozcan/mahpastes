//go:build android && cgo

package main

/*
#cgo LDFLAGS: -llog
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"sync"
	"unsafe"

	"go-clipboard/internal/mobilecore"
)

var (
	engineMu sync.Mutex
	engine   = mobilecore.NewEngine()
)

func marshalJSONBytes(v any) ([]byte, *C.char, C.int) {
	b, err := json.Marshal(v)
	if err != nil {
		b = []byte(`{"error":"json marshal failed"}`)
	}
	ptr := C.CBytes(b)
	return b, (*C.char)(ptr), C.int(len(b))
}

//export MahpastesStartBytes
func MahpastesStartBytes(dataDirPtr *C.char, dataDirLen C.int, outLen *C.int) *C.char {
	var dataDir string
	if dataDirPtr != nil && dataDirLen > 0 {
		dataDir = C.GoStringN(dataDirPtr, dataDirLen)
	}
	engineMu.Lock()
	eng := engine
	engineMu.Unlock()

	res, err := eng.Start(dataDir)
	if err != nil {
		_, ptr, n := marshalJSONBytes(map[string]any{"error": err.Error()})
		*outLen = n
		return ptr
	}
	_, ptr, n := marshalJSONBytes(res)
	*outLen = n
	return ptr
}

//export MahpastesStopBytes
func MahpastesStopBytes(outLen *C.int) *C.char {
	engineMu.Lock()
	eng := engine
	engineMu.Unlock()

	if err := eng.Stop(); err != nil {
		_, ptr, n := marshalJSONBytes(map[string]any{"error": err.Error()})
		*outLen = n
		return ptr
	}
	_, ptr, n := marshalJSONBytes(map[string]any{"ok": true})
	*outLen = n
	return ptr
}

//export MahpastesNotifyNetworkChanged
func MahpastesNotifyNetworkChanged() {
	engineMu.Lock()
	eng := engine
	engineMu.Unlock()

	eng.NotifyNetworkChanged()
}

//export MahpastesFreeBytes
func MahpastesFreeBytes(p *C.char) {
	if p != nil {
		C.free(unsafe.Pointer(p))
	}
}

func main() {}
