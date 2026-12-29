package imagebuilder

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// ParsePortSpec parses a port to expose the way Docker does:
// "[[ip:]hostPort:]containerPort[/protocol]", where each port is a number or a
// range ("8000-8002") from 0 to 65535, and the protocol is tcp, udp or sctp in
// any case. It returns the "port/protocol" keys to expose: one for each port in
// the range, with the protocol in lower case, tcp if there is none. The host
// part is only checked, since exposing a port doesn't publish it.
func ParsePortSpec(spec string) ([]string, error) {
	host, containerPort := "", spec
	if i := strings.LastIndex(spec, ":"); i >= 0 {
		host, containerPort = spec[:i], spec[i+1:]
	}
	containerPort, proto, _ := strings.Cut(containerPort, "/")
	if containerPort == "" {
		return nil, fmt.Errorf("no port specified: %q", spec)
	}
	proto = strings.ToLower(proto)
	switch proto {
	case "":
		proto = "tcp"
	case "tcp", "udp", "sctp":
	default:
		return nil, fmt.Errorf("invalid proto: %s", proto)
	}
	first, last, ok := parsePortRange(containerPort)
	if !ok {
		return nil, fmt.Errorf("invalid containerPort: %s", containerPort)
	}
	hostPort, err := splitHostIP(host)
	if err != nil {
		return nil, err
	}
	if hostPort != "" {
		hostFirst, hostLast, ok := parsePortRange(hostPort)
		if !ok {
			return nil, fmt.Errorf("invalid hostPort: %s", hostPort)
		}
		// Any host range is fine for a single container port.
		if first != last && hostLast-hostFirst != last-first {
			return nil, fmt.Errorf("invalid ranges specified for container and host Ports: %s and %s", containerPort, hostPort)
		}
	}
	ports := make([]string, 0, last-first+1)
	for port := first; port <= last; port++ {
		ports = append(ports, fmt.Sprintf("%d/%s", port, proto))
	}
	return ports, nil
}

// splitHostIP checks the IP address in host, "[ip:]hostPort", and returns the
// hostPort part.
func splitHostIP(host string) (hostPort string, err error) {
	i := strings.LastIndex(host, ":")
	if i < 0 {
		return host, nil
	}
	ip, hostPort := host[:i], host[i+1:]
	if strings.HasPrefix(ip, "[") {
		// Strip [] from an IPv6 address.
		rawIP, _, err := net.SplitHostPort(ip + ":")
		if err != nil {
			return "", fmt.Errorf("invalid IP address: %s", ip)
		}
		ip = rawIP
	}
	if ip != "" && net.ParseIP(ip) == nil {
		return "", fmt.Errorf("invalid IP address: %s", ip)
	}
	return hostPort, nil
}

// parsePortRange parses "port" or "first-last", each from 0 to 65535.
func parsePortRange(ports string) (first, last int, ok bool) {
	start, end, isRange := strings.Cut(ports, "-")
	first, err := strconv.Atoi(start)
	if err != nil || first < 0 || first > 65535 {
		return 0, 0, false
	}
	if !isRange {
		return first, first, true
	}
	last, err = strconv.Atoi(end)
	if err != nil || last < first || last > 65535 {
		return 0, 0, false
	}
	return first, last, true
}
