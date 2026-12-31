//go:build !android

package app

import "golang.design/x/clipboard"

func initPlatformClipboard() error {
	return clipboard.Init()
}
