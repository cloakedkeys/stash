package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/stashapp/stash/internal/manager/config"
)

func TestGetRequestIPTrustedProxies(t *testing.T) {
	_, trustedNet, err := net.ParseCIDR("10.0.0.0/24")
	require.NoError(t, err)
	trustedNets := []net.IPNet{*trustedNet}
	trustedAddrs := []net.IP{net.ParseIP("127.0.0.1")}

	tests := []struct {
		name         string
		remoteAddr   string
		xff          string
		xffLines     []string // separate headers, instead of xff
		trustedNets  []net.IPNet
		trustedAddrs []net.IP
		wantIP       string
		wantErr      bool
	}{
		{
			name:         "LAN client cannot spoof XFF when not in trusted_proxies",
			remoteAddr:   "192.168.1.50:54321",
			xff:          "127.0.0.1",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantIP:       "192.168.1.50",
		},
		{
			name:         "Tailscale CGNAT client cannot spoof XFF when not in trusted_proxies",
			remoteAddr:   "100.64.1.5:54321",
			xff:          "127.0.0.1",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantIP:       "100.64.1.5",
		},
		{
			name:         "Local client sending a public address only loses access",
			remoteAddr:   "100.64.1.5:54321",
			xff:          "1.2.3.4",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantIP:       "1.2.3.4",
		},
		{
			name:         "External visitor through a local proxy missing in trusted_proxies stays external",
			remoteAddr:   "172.18.0.2:54321",
			xff:          "203.0.113.10",
			trustedNets:  nil,
			trustedAddrs: []net.IP{net.ParseIP("198.51.100.9")},
			wantIP:       "203.0.113.10",
		},
		{
			name:         "External visitor through a listed external proxy and an unlisted local one stays external",
			remoteAddr:   "172.18.0.2:54321",
			xff:          "127.0.0.1, 203.0.113.10, 198.51.100.9",
			trustedNets:  nil,
			trustedAddrs: []net.IP{net.ParseIP("198.51.100.9")},
			wantIP:       "203.0.113.10",
		},
		{
			name:         "External visitor through an unlisted local proxy before a listed one stays external",
			remoteAddr:   "127.0.0.1:54321",
			xff:          "203.0.113.10, 192.168.1.9",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantIP:       "203.0.113.10",
		},
		{
			name:         "Local client through an unlisted local proxy can't choose its address",
			remoteAddr:   "192.168.1.9:54321",
			xff:          "10.1.1.1, 192.168.1.50",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantIP:       "192.168.1.9",
		},
		{
			name:       "Address added by the proxy as another header is used",
			remoteAddr: "172.18.0.2:54321",
			xffLines:   []string{"127.0.0.1", "203.0.113.10"},
			wantIP:     "203.0.113.10",
		},
		{
			name:       "Request without the header",
			remoteAddr: "192.168.1.50:54321",
			wantIP:     "192.168.1.50",
		},
		{
			name:         "Default (empty trusted_proxies) trusts local reverse proxy and walks right-to-left",
			remoteAddr:   "172.18.0.2:54321",
			xff:          "1.2.3.4, 203.0.113.10",
			trustedNets:  nil,
			trustedAddrs: nil,
			wantIP:       "203.0.113.10",
		},
		{
			name:         "Default (empty trusted_proxies) ignores XFF from public peer",
			remoteAddr:   "203.0.113.99:54321",
			xff:          "127.0.0.1",
			trustedNets:  nil,
			trustedAddrs: nil,
			wantIP:       "203.0.113.99",
		},
		{
			name:         "Trusted proxy walks right-to-left and ignores spoofed leftmost IP",
			remoteAddr:   "127.0.0.1:54321",
			xff:          "10.1.1.1, 100.64.1.5",
			trustedNets:  trustedNets,
			trustedAddrs: trustedAddrs,
			wantIP:       "100.64.1.5",
		},
		{
			name:         "Multi-hop trusted proxies return first untrusted IP from right",
			remoteAddr:   "127.0.0.1:54321",
			xff:          "10.1.1.1, 192.168.1.50, 10.0.0.2",
			trustedNets:  trustedNets,
			trustedAddrs: trustedAddrs,
			wantIP:       "192.168.1.50",
		},
		{
			name:         "Single-hop trusted proxy returns forwarded client IP",
			remoteAddr:   "127.0.0.1:54321",
			xff:          "192.168.1.77",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantIP:       "192.168.1.77",
		},
		{
			name:         "Invalid IP in XFF from trusted proxy returns error",
			remoteAddr:   "127.0.0.1:54321",
			xff:          "not-an-ip",
			trustedNets:  nil,
			trustedAddrs: trustedAddrs,
			wantErr:      true,
		},
		{
			name:         "Trusted public proxy behind an unlisted local one, without the visitor",
			remoteAddr:   "172.18.0.2:54321",
			xff:          "198.51.100.9",
			trustedAddrs: []net.IP{net.ParseIP("198.51.100.9")},
			wantIP:       "198.51.100.9",
		},
		{
			name:         "Trusted public proxy behind an unlisted local one, with the visitor",
			remoteAddr:   "172.18.0.2:54321",
			xff:          "1.2.3.4, 198.51.100.9",
			trustedAddrs: []net.IP{net.ParseIP("198.51.100.9")},
			wantIP:       "1.2.3.4",
		},
		{
			name:         "A made-up local address before them doesn't make it local",
			remoteAddr:   "172.18.0.2:54321",
			xff:          "192.168.1.1, 198.51.100.9",
			trustedAddrs: []net.IP{net.ParseIP("198.51.100.9")},
			wantIP:       "198.51.100.9",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			for _, line := range tc.xffLines {
				req.Header.Add("X-Forwarded-For", line)
			}

			got, _, err := getRequestIPs(req, tc.trustedNets, tc.trustedAddrs)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantIP, got.String())
		})
	}
}

// A client that isn't a trusted proxy can send any address. It may make itself
// external, but not get a new limit for its login attempts with each one.
func TestMadeUpAddressDoesNotAvoidLimit(t *testing.T) {
	c := config.GetInstance()
	c.SetInterface(config.TrustedProxies, []string{"127.0.0.1"})
	defer c.SetInterface(config.TrustedProxies, []string{})

	for _, tt := range []struct{ remote, forwarded, access, limit string }{
		// a device in the local network, directly and through the proxy
		{"192.168.1.50:1", "1.2.3.4", "1.2.3.4", "192.168.1.50"},
		{"192.168.1.50:1", "5.6.7.8", "5.6.7.8", "192.168.1.50"},
		{"127.0.0.1:1", "5.6.7.8, 192.168.1.50", "5.6.7.8", "192.168.1.50"},
		// what the trusted proxy says is true
		{"127.0.0.1:1", "9.9.9.9, 1.2.3.4", "1.2.3.4", "1.2.3.4"},
		{"192.168.1.50:1", "", "192.168.1.50", "192.168.1.50"},
	} {
		var access net.IP
		var limit string
		handler := RequestIPMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			var err error
			access, err = getRequestIPFromCtx(r.Context())
			require.NoError(t, err)
			limit, err = keyByIP(r)
			require.NoError(t, err)
		}))
		r := httptest.NewRequest(http.MethodPost, "/login", nil)
		r.RemoteAddr = tt.remote
		if tt.forwarded != "" {
			r.Header.Set("X-Forwarded-For", tt.forwarded)
		}
		handler.ServeHTTP(httptest.NewRecorder(), r)
		require.Equal(t, tt.access, access.String(), tt)
		require.Equal(t, tt.limit, limit, tt)
	}
}
