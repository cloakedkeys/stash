package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/stashapp/stash/internal/manager/config"
	"github.com/stashapp/stash/pkg/logger"
)

// RequestIPMiddleware is a middleware that adds the client's IP address to the request context.
// This can be used by handlers to perform IP-based rate limiting or other IP-based logic.
func RequestIPMiddleware(next http.Handler) http.Handler {
	trustedProxies := config.GetInstance().GetTrustedProxies()
	var trustedNets []net.IPNet
	var trustedAddrs []net.IP

	for _, proxy := range trustedProxies {
		if strings.Contains(proxy, "/") {
			_, net, err := net.ParseCIDR(proxy)
			if err != nil {
				logger.Warnf("Invalid trusted proxy CIDR: %s", proxy)
				continue
			}
			trustedNets = append(trustedNets, *net)
		} else {
			ip := net.ParseIP(proxy)
			if ip == nil {
				logger.Warnf("Invalid trusted proxy IP: %s", proxy)
				continue
			}
			trustedAddrs = append(trustedAddrs, ip)
		}
	}

	fn := func(w http.ResponseWriter, r *http.Request) {
		requestIP, limitIP, err := getRequestIPs(r, trustedNets, trustedAddrs)
		if err != nil {
			// reject requests with invalid IPs
			logger.Warnf("Rejecting request with invalid IP: %v", err)
			http.Error(w, "Invalid IP address", http.StatusBadRequest)
			return
		}

		ctx := context.WithValue(r.Context(), IPCtxKey, requestIP)
		ctx = context.WithValue(ctx, limitIPCtxKey, limitIP)
		if len(trustedNets)+len(trustedAddrs) > 0 {
			// otherwise, any device in the local network could have sent it
			ctx = context.WithValue(ctx, verifiedIPCtxKey, limitIP)
		}
		r = r.WithContext(ctx)

		next.ServeHTTP(w, r)
	}

	return http.HandlerFunc(fn)
}

func getRequestIPFromCtx(ctx context.Context) (net.IP, error) {
	ctxVal := ctx.Value(IPCtxKey)
	if ctxVal == nil {
		return nil, errors.New("IP address not found in context")
	}

	requestIP, ok := ctxVal.(net.IP)
	if !ok {
		return nil, errors.New("IP address in context has invalid type")
	}

	return requestIP, nil
}

func isLocalIP(requestIP net.IP) bool {
	_, cgNatAddrSpace, _ := net.ParseCIDR("100.64.0.0/10")
	return requestIP.IsPrivate() || requestIP.IsLoopback() || requestIP.IsLinkLocalUnicast() || cgNatAddrSpace.Contains(requestIP)
}

func isTrustedProxy(requestIP net.IP, trustedNets []net.IPNet, trustedAddrs []net.IP) bool {
	for _, net := range trustedNets {
		if net.Contains(requestIP) {
			return true
		}
	}

	for _, addr := range trustedAddrs {
		if addr.Equal(requestIP) {
			return true
		}
	}

	return false
}

// getRequestIPs returns the address that decides whether the client is external,
// and the one to limit its attempts by. They only differ if the first one could
// be made up by the client: it would get around the limit with another one for
// each request.
func getRequestIPs(r *http.Request, trustedNets []net.IPNet, trustedAddrs []net.IP) (requestIP net.IP, limitIP net.IP, err error) {
	requestIPString, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return nil, nil, fmt.Errorf("error parsing remote host (%s): %v", r.RemoteAddr, err)
	}

	// presence of scope ID in IPv6 addresses prevents parsing. Remove if present
	scopeIDIndex := strings.Index(requestIPString, "%")
	if scopeIDIndex != -1 {
		requestIPString = requestIPString[0:scopeIDIndex]
	}

	requestIP = net.ParseIP(requestIPString)
	if requestIP == nil {
		return nil, nil, fmt.Errorf("unable to parse remote host (%s)", requestIPString)
	}
	limitIP = requestIP

	// Without trusted_proxies, local addresses are trusted, so that a reverse proxy
	// on the network or in Docker works by default.
	proxiesConfigured := len(trustedNets) > 0 || len(trustedAddrs) > 0
	isTrustedHop := func(ip net.IP) bool {
		if proxiesConfigured {
			return isTrustedProxy(ip, trustedNets, trustedAddrs)
		}
		return isLocalIP(ip)
	}

	// Each proxy adds the address it got the request from, either to the end of
	// the header or as another header after it. The client can send anything
	// before that. So start at the end, and stop at the first address which isn't
	// a trusted proxy.
	//
	// If this is a local address, it can be the client, or a proxy missing in
	// trusted_proxies. Hence, also look for an external address before it. It's
	// possibly made up, but this can only take away access.
	trusted := isTrustedHop(requestIP)
	if !trusted && !isLocalIP(requestIP) {
		return requestIP, limitIP, nil
	}

	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if strings.TrimSpace(forwarded) == "" {
		return requestIP, limitIP, nil
	}

	proxyChain := strings.Split(forwarded, ",")
	for i := len(proxyChain) - 1; i >= 0; i-- {
		entry := strings.TrimSpace(proxyChain[i])
		ip := net.ParseIP(entry)
		if ip == nil {
			return nil, nil, fmt.Errorf("unable to parse client IP from X-Forwarded-For header: %s", entry)
		}

		external := !isTrustedHop(ip) && !isLocalIP(ip)
		if trusted {
			limitIP = ip
		}
		// A trusted proxy with a public address isn't the visitor, but it means
		// that the request came from outside. Keep looking for the visitor.
		if trusted || !isLocalIP(ip) {
			requestIP = ip
		}
		if external {
			break
		}
		trusted = trusted && isTrustedHop(ip)
	}

	return requestIP, limitIP, nil
}
