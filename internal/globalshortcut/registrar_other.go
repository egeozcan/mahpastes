//go:build !(darwin && cgo) && !windows && !(linux && cgo)

package globalshortcut

// NewSystemRegistrar returns the platform's registrar; this build has none.
func NewSystemRegistrar() (Registrar, error) { return nil, ErrUnsupported }
