package netutil

import (
	"net"
	"strings"
)

var ignoredAdapterSubstrings = []string{
	"vethernet",
	"wsl",
	"docker",
	"vmware",
	"virtualbox",
	"vbox",
	"hyper-v",
	"tailscale",
	"zerotier",
	"hamachi",
	"wireguard",
	"nordlynx",
	"openvpn",
	"proton",
	"mullvad",
	"radmin",
	"wi-fi direct",
	"wifi direct",
	"loopback",
	"bluetooth",
}

// PreferredLocalIP returns the best non-loopback IPv4 address for LAN/Wi-Fi pairing.
func PreferredLocalIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}

	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isIgnoredAdapter(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			ipStr := ip4.String()
			// Prefer 192.168.x.x (most common Wi-Fi / Hotspot LAN)
			if ip4[0] == 192 && ip4[1] == 168 {
				return ipStr
			}
			if fallback == "" && isPrivateIPv4(ip4) {
				fallback = ipStr
			}
		}
	}

	if fallback != "" {
		return fallback
	}
	return "127.0.0.1"
}

func isIgnoredAdapter(name string) bool {
	lower := strings.ToLower(name)
	for _, sub := range ignoredAdapterSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

func isPrivateIPv4(ip net.IP) bool {
	return ip[0] == 10 ||
		(ip[0] == 172 && ip[1] >= 16 && ip[1] <= 31) ||
		(ip[0] == 192 && ip[1] == 168)
}
