//go:build !android

package app

import (
	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
)

func platformHostOptions() []libp2p.Option {
	return nil
}

func newPlatformMDNS(h host.Host, serviceTag string, notifee mdns.Notifee) mdns.Service {
	return mdns.NewMdnsService(h, serviceTag, notifee)
}
