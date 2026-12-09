package discovery

import (
	"net"
	"os"

	"github.com/gokoda/core/errs"
)

// AdvertiseAddr returns the address a server listening on bound (such as
// "[::]:9090") should register, so other services can reach it.
//
// advertise, when set, wins: a "host:port", or a host alone, which takes
// bound's port. Otherwise a specific host in bound is kept, and a wildcard
// one ("", "0.0.0.0", "::") is replaced by this machine's address: its
// first IPv4 address that isn't loopback, else its first global IPv6 one
// (as on Railway's private network), else its host name. That is the pod
// IP on Kubernetes and the container's address under Docker; set
// advertise when it isn't the one others should use, as behind NAT.
func AdvertiseAddr(advertise, bound string) (string, error) {
	_, port, err := net.SplitHostPort(bound)
	if err != nil {
		return "", errs.Wrap(err, errs.KindInvalid, "discovery: listen address %q", bound)
	}
	if advertise != "" {
		if h, p, err := net.SplitHostPort(advertise); err == nil {
			if h == "" || p == "" {
				return "", errs.Invalid("discovery: advertise address %q needs a host and port", advertise)
			}
			return advertise, nil
		}
		return net.JoinHostPort(advertise, port), nil
	}
	host, _, _ := net.SplitHostPort(bound)
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		return bound, nil
	}
	host, err = localHost()
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(host, port), nil
}

// localHost picks the machine's address for AdvertiseAddr.
func localHost() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		var v6 string
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
				continue
			}
			if v4 := n.IP.To4(); v4 != nil {
				return v4.String(), nil
			}
			if v6 == "" && n.IP.IsGlobalUnicast() {
				v6 = n.IP.String()
			}
		}
		if v6 != "" {
			return v6, nil
		}
	}
	host, herr := os.Hostname()
	if herr != nil || host == "" {
		return "", errs.Invalid("discovery: can't find this machine's address; set the advertise address")
	}
	return host, nil
}
