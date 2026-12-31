//go:build android

package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net"
	"strings"
	"sync"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/discovery/mdns"
	"github.com/libp2p/zeroconf/v2"
	ma "github.com/multiformats/go-multiaddr"
	manet "github.com/multiformats/go-multiaddr/net"
	"github.com/wlynxg/anet"
)

// platformHostOptions augments libp2p on Android with an AddrsFactory backed by
// wlynxg/anet so local Wi-Fi/LAN addresses are discovered without netlinkrib
// (which Android API 30+ SELinux blocks).
func platformHostOptions() []libp2p.Option {
	return []libp2p.Option{
		libp2p.AddrsFactory(androidAddrsFactory),
	}
}

func androidAddrsFactory(addrs []ma.Multiaddr) []ma.Multiaddr {
	lanIPs := androidLocalIPs()
	if len(lanIPs) == 0 {
		return addrs
	}
	seen := make(map[string]struct{}, len(addrs)+len(lanIPs)*2)
	out := make([]ma.Multiaddr, 0, len(addrs)+len(lanIPs)*2)
	for _, a := range addrs {
		s := a.String()
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, a)
		}
	}

	// Expand any loopback/unspecified listen addresses with actual LAN IPs.
	for _, a := range addrs {
		first, rest := ma.SplitFirst(a)
		if first == nil || rest == nil {
			continue
		}
		if first.Protocol().Code != ma.P_IP4 && first.Protocol().Code != ma.P_IP6 {
			continue
		}
		val := first.Value()
		if val != "0.0.0.0" && val != "127.0.0.1" && val != "::" && val != "::1" {
			continue
		}
		for _, ip := range lanIPs {
			ipMA, err := manet.FromIP(ip)
			if err != nil {
				continue
			}
			// Match address family
			if first.Protocol().Code == ma.P_IP4 && ip.To4() == nil {
				continue
			}
			if first.Protocol().Code == ma.P_IP6 && ip.To4() != nil {
				continue
			}
			combined := ipMA.Encapsulate(rest)
			s := combined.String()
			if _, ok := seen[s]; !ok {
				seen[s] = struct{}{}
				out = append(out, combined)
			}
		}
	}
	return out
}

func androidLocalIPs() []net.IP {
	addrs, err := anet.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var ips []net.IP
	for _, a := range addrs {
		var ip net.IP
		switch v := a.(type) {
		case *net.IPNet:
			ip = v.IP
		case *net.IPAddr:
			ip = v.IP
		}
		if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
			continue
		}
		ips = append(ips, ip)
	}
	return ips
}

func androidMulticastIfaces() []net.Interface {
	all, err := anet.Interfaces()
	if err != nil {
		return nil
	}
	var out []net.Interface
	for _, ifi := range all {
		if (ifi.Flags&net.FlagUp) != 0 && (ifi.Flags&net.FlagMulticast) != 0 && (ifi.Flags&net.FlagLoopback) == 0 {
			out = append(out, ifi)
		}
	}
	return out
}

type androidMDNSService struct {
	host       host.Host
	serviceTag string
	notifee    mdns.Notifee
	peerName   string

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	server *zeroconf.Server
}

func newPlatformMDNS(h host.Host, serviceTag string, notifee mdns.Notifee) mdns.Service {
	var rb [16]byte
	_, _ = rand.Read(rb[:])
	ctx, cancel := context.WithCancel(context.Background())
	return &androidMDNSService{
		host:       h,
		serviceTag: serviceTag,
		notifee:    notifee,
		peerName:   "mp-" + hex.EncodeToString(rb[:]),
		ctx:        ctx,
		cancel:     cancel,
	}
}

func (s *androidMDNSService) Start() error {
	ifaces := androidMulticastIfaces()
	if len(ifaces) == 0 {
		return errors.New("no active multicast interfaces found via anet")
	}

	// Register our LAN p2p addresses via zeroconf using explicit anet interfaces.
	addrs := androidAddrsFactory(s.host.Network().ListenAddresses())
	p2pAddrs, err := peer.AddrInfoToP2pAddrs(&peer.AddrInfo{
		ID:    s.host.ID(),
		Addrs: addrs,
	})
	if err == nil {
		var txts []string
		var ipStrings []string
		seenIP := map[string]bool{}
		for _, a := range p2pAddrs {
			first, _ := ma.SplitFirst(a)
			if first == nil {
				continue
			}
			if first.Protocol().Code != ma.P_IP4 && first.Protocol().Code != ma.P_IP6 {
				continue
			}
			ip := net.ParseIP(first.Value())
			if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() {
				continue
			}
			txts = append(txts, "dnsaddr="+a.String())
			if !seenIP[ip.String()] {
				seenIP[ip.String()] = true
				ipStrings = append(ipStrings, ip.String())
			}
		}
		if len(txts) > 0 && len(ipStrings) > 0 {
			srv, regErr := zeroconf.RegisterProxy(
				s.peerName,
				s.serviceTag,
				"local",
				4001,
				s.peerName,
				ipStrings,
				txts,
				ifaces,
			)
			if regErr != nil {
				log.Printf("share: android mdns register (non-fatal): %v", regErr)
			} else {
				s.server = srv
			}
		}
	}

	// Always browse for desktop/mobile peers on the LAN using explicit anet interfaces.
	// Use runBrowseConsumer so shutdown never deadlocks if zeroconf.Browse returns
	// immediately without closing the entries channel.
	entries := make(chan *zeroconf.ServiceEntry, 128)
	runBrowseConsumer(
		s.ctx,
		&s.wg,
		entries,
		func(ctx context.Context, ch chan *zeroconf.ServiceEntry) error {
			return zeroconf.Browse(ctx, s.serviceTag, "local", ch, zeroconf.SelectIfaces(ifaces))
		},
		func(entry *zeroconf.ServiceEntry) {
			var foundAddrs []ma.Multiaddr
			for _, txt := range entry.Text {
				if !strings.HasPrefix(txt, "dnsaddr=") {
					continue
				}
				m, err := ma.NewMultiaddr(strings.TrimPrefix(txt, "dnsaddr="))
				if err == nil {
					foundAddrs = append(foundAddrs, m)
				}
			}
			infos, err := peer.AddrInfosFromP2pAddrs(foundAddrs...)
			if err != nil {
				return
			}
			for _, info := range infos {
				if info.ID == s.host.ID() {
					continue
				}
				go s.notifee.HandlePeerFound(info)
			}
		},
		func(err error) {
			log.Printf("share: android mdns browse ended: %v", err)
		},
	)

	log.Printf("share: android mdns started on %d interface(s)", len(ifaces))
	return nil
}

func (s *androidMDNSService) Close() error {
	s.cancel()
	if s.server != nil {
		s.server.Shutdown()
	}
	s.wg.Wait()
	return nil
}
