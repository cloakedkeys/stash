package scraper

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"codeberg.org/enetx/g"
	"codeberg.org/enetx/surf"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	jsoniter "github.com/json-iterator/go"
	"golang.org/x/net/html/charset"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/utils"
)

const scrapeDefaultSleep = time.Second * 2

var proxyAuthRE = regexp.MustCompile(`^(https?:\/\/)(([\P{Cc}]+):([\P{Cc}]+)@)?(([a-zA-Z0-9][a-zA-Z0-9.-]*)(:[0-9]{1,5})?)`)

func loadURL(ctx context.Context, loadURL string, client *http.Client, def Definition, globalConfig GlobalConfig, preferRawJSON bool) (io.Reader, error) {
	driverOptions := def.DriverOptions
	if driverOptions != nil {
		switch {
		case driverOptions.UseCDP:
			return urlFromCDP(ctx, loadURL, *driverOptions, globalConfig, preferRawJSON)
		case def.usesSurf():
			return urlFromSurf(ctx, loadURL, *driverOptions, def, globalConfig)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loadURL, nil)
	if err != nil {
		return nil, err
	}

	jar, err := def.jar()
	if err != nil {
		return nil, fmt.Errorf("error creating cookie jar: %w", err)
	}

	u, err := url.Parse(loadURL)
	if err != nil {
		return nil, fmt.Errorf("error parsing url %s: %w", loadURL, err)
	}

	// Fetch relevant cookies from the jar for url u and add them to the request
	cookies := jar.Cookies(u)
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}

	userAgent := globalConfig.GetScraperUserAgent()
	if userAgent == "" {
		userAgent = utils.UserAgent()
	}
	req.Header.Set("User-Agent", userAgent)

	if driverOptions != nil { // setting the Headers after the UA allows us to override it from inside the scraper
		for _, h := range driverOptions.Headers {
			if h.Key != "" {
				req.Header.Set(h.Key, h.Value)
				logger.Debugf("[scraper] adding header <%s:%s>", h.Key, h.Value)
			}
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http error %d:%s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	bodyReader := bytes.NewReader(body)
	printCookies(jar, def, "Jar cookies found for scraper urls")
	return charset.NewReader(bodyReader, resp.Header.Get("Content-Type"))
}

// func urlFromSurf uses enetx/surf with TLS browser emulation to bypass fingerprint-based blocking.
// this is a step down from CDP but faster and more lightweight and can succeed where CDP might fail
func urlFromSurf(ctx context.Context, loadURL string, driverOptions scraperDriverOptions, def Definition, globalConfig GlobalConfig) (io.Reader, error) {
	client, jar, err := surfClient(ctx, def, globalConfig)
	if err != nil {
		return nil, err
	}

	// try to mimic normal method above
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, loadURL, nil)
	if err != nil {
		return nil, err
	}
	// remove User-Agent header. This undermines TLS fingerprinting
	// because of GREASE (RFC 8701)
	// older fingerprints + UAs are still sustainable.
	for _, h := range driverOptions.Headers {
		if h.Key != "" {
			if strings.ToLower(h.Key) == "user-agent" {
				continue
			}
			req.Header.Set(h.Key, h.Value)
			logger.Debugf("[scraper] adding header <%s:%s>", h.Key, h.Value)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http error %d:%s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	bodyReader := bytes.NewReader(body)
	printCookies(jar, def, "Jar cookies found for scraper urls")
	return charset.NewReader(bodyReader, resp.Header.Get("Content-Type"))
}

// usesSurf reports whether loadURL fetches this scraper's pages with Surf.
// CDP takes precedence over Surf.
func (c Definition) usesSurf() bool {
	return c.DriverOptions != nil && c.DriverOptions.UseSurf && !c.DriverOptions.UseCDP
}

type surfSessionKey struct{}

type surfConn struct {
	client *http.Client
	jar    *cookiejar.Jar
}

// surfSession shares one Surf client and cookie jar per scraper between the
// page loads and image downloads of a single scrape.
type surfSession struct {
	mu    sync.Mutex
	conns map[string]surfConn // keyed by scraper ID
}

// withSurfSession scopes Surf clients created through ctx to one scrape.
// The returned func closes the clients' idle connections.
func withSurfSession(ctx context.Context) (context.Context, func()) {
	s := &surfSession{conns: map[string]surfConn{}}
	return context.WithValue(ctx, surfSessionKey{}, s), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, c := range s.conns {
			c.client.CloseIdleConnections()
		}
	}
}

// surfClient returns the scrape's Surf client for def, creating it on first use.
// Without a session in ctx it returns a new client each call.
func surfClient(ctx context.Context, def Definition, globalConfig GlobalConfig) (*http.Client, *cookiejar.Jar, error) {
	s, _ := ctx.Value(surfSessionKey{}).(*surfSession)
	if s == nil {
		return newSurfHTTPClient(def, globalConfig)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.conns[def.ID]
	if !ok {
		client, jar, err := newSurfHTTPClient(def, globalConfig)
		if err != nil {
			return nil, nil, err
		}
		c = surfConn{client: client, jar: jar}
		s.conns[def.ID] = c
	}
	return c.client, c.jar, nil
}

func newSurfHTTPClient(def Definition, globalConfig GlobalConfig) (*http.Client, *cookiejar.Jar, error) {
	jar, err := def.jar()
	if err != nil {
		return nil, nil, fmt.Errorf("error creating cookie jar: %w", err)
	}

	builder := surf.NewClient().Builder().Impersonate().Chrome()
	if proxyURL := globalConfig.GetProxy(); proxyURL != "" {
		// Avoid applying an environment proxy in addition to the configured one.
		builder = builder.Proxy("").Proxy(g.String(proxyURL))
	}
	// surf skips certificate verification by default
	if globalConfig.GetScraperCertCheck() {
		builder = builder.SecureTLS()
	}

	client := builder.Build().Unwrap().Std()
	client.Jar = jar
	client.Timeout = scrapeGetTimeout
	client.CheckRedirect = checkRedirect
	return client, jar, nil
}

// func urlFromCDP uses chrome cdp and DOM to load and process the url
// if remote is set as true in the scraperConfig  it will try to use localhost:9222
// else it will look for google-chrome in path
//
// preferRawJSON is true for JSON scrapers (read raw body) and false for
// XPath scrapers (always need the HTML-wrapped OuterHTML view).
func urlFromCDP(ctx context.Context, urlCDP string, driverOptions scraperDriverOptions, globalConfig GlobalConfig, preferRawJSON bool) (io.Reader, error) {
	if !driverOptions.UseCDP {
		return nil, fmt.Errorf("url shouldn't be fetched through CDP")
	}

	sleepDuration := scrapeDefaultSleep

	if driverOptions.Sleep > 0 {
		sleepDuration = time.Duration(driverOptions.Sleep) * time.Second
	}

	// if scraperCDPPath is a remote address, then allocate accordingly
	cdpPath := globalConfig.GetScraperCDPPath()
	var cancelAct context.CancelFunc

	if isCDPPathHTTP(globalConfig) || isCDPPathWS(globalConfig) {
		remote, err := resolveRemoteCDP(ctx, cdpPath)
		if err != nil {
			return nil, err
		}

		ctx, cancelAct = chromedp.NewRemoteAllocator(ctx, remote)
	} else {
		// use a temporary user directory for chrome
		dir, err := os.MkdirTemp("", "stash-chromedp")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)

		opts := append(chromedp.DefaultExecAllocatorOptions[:],
			chromedp.UserDataDir(dir),
		)
		if cdpPath != "" {
			opts = append(opts, chromedp.ExecPath(cdpPath))
		}
		if globalConfig.GetProxy() != "" {
			url, _, _ := splitProxyAuth(globalConfig.GetProxy())
			// Chrome resolves SOCKS5 hostnames through the proxy, but only
			// recognises the socks5 scheme (not Go's socks5h alias).
			url = strings.Replace(url, "socks5h://", "socks5://", 1)
			opts = append(opts, chromedp.ProxyServer(url))
		}

		ctx, cancelAct = chromedp.NewExecAllocator(ctx, opts...)
	}

	defer cancelAct()

	ctx, cancel := chromedp.NewContext(ctx)
	defer cancel()

	// add a fixed timeout for the http request
	ctx, cancel = context.WithTimeout(ctx, scrapeGetTimeout)
	defer cancel()

	var res string
	headers := cdpHeaders(driverOptions)

	// Track the main frame's latest document for the raw-JSON-body path below.
	// Main frame ID is set from the first action, once the target exists.
	var jsonDoc jsonDocumentTracker
	chromedp.ListenTarget(ctx, func(ev interface{}) {
		if ev, ok := ev.(*network.EventResponseReceived); ok {
			if ev.Type == network.ResourceTypeDocument {
				jsonDoc.markDocument(ev.FrameID, ev.RequestID, ev.Response.MimeType)
			}
		}
	})

	if proxyUsesAuth(globalConfig.GetProxy()) {
		_, user, pass := splitProxyAuth(globalConfig.GetProxy())

		// Based on https://github.com/chromedp/examples/blob/master/proxy/main.go
		lctx, lcancel := context.WithCancel(ctx)
		chromedp.ListenTarget(lctx, func(ev interface{}) {
			switch ev := ev.(type) {
			case *fetch.EventRequestPaused:
				go func() {
					_ = chromedp.Run(ctx, fetch.ContinueRequest(ev.RequestID))
				}()
			case *fetch.EventAuthRequired:
				if ev.AuthChallenge.Source == fetch.AuthChallengeSourceProxy {
					go func() {
						_ = chromedp.Run(ctx,
							fetch.ContinueWithAuth(ev.RequestID, &fetch.AuthChallengeResponse{
								Response: fetch.AuthChallengeResponseResponseProvideCredentials,
								Username: user,
								Password: pass,
							}),
							// Chrome will remember the credential for the current instance,
							// so we can disable the fetch domain once credential is provided.
							// Please file an issue if Chrome does not work in this way.
							fetch.Disable(),
						)
						// and cancel the event handler too.
						lcancel()
					}()
				}
			}
		})
	}

	err := chromedp.Run(ctx,
		chromedp.ActionFunc(func(ctx context.Context) error {
			tree, err := page.GetFrameTree().Do(ctx)
			if err != nil {
				return err
			}
			jsonDoc.setMainFrame(tree.Frame.ID)
			return nil
		}),
		network.Enable(),
		setCDPCookies(driverOptions),
		printCDPCookies(driverOptions, "Cookies found"),
		network.SetExtraHTTPHeaders(network.Headers(headers)),
		chromedp.Navigate(urlCDP),
		chromedp.Sleep(sleepDuration),
		setCDPClicks(driverOptions),
		chromedp.ActionFunc(func(ctx context.Context) error {
			requestID, isJSON := jsonDoc.mainDocument()

			if preferRawJSON && isJSON {
				body, err := network.GetResponseBody(requestID).Do(ctx)
				if err != nil {
					// e.g. evicted from Chrome's cache.
					logger.Warnf("[scraper] could not get raw response body for JSON document, falling back to OuterHTML (the scrape will likely still fail as a result): %v", err)
					return chromedp.OuterHTML("html", &res, chromedp.ByQuery).Do(ctx)
				}
				res = string(body)
				return nil
			}
			return chromedp.OuterHTML("html", &res, chromedp.ByQuery).Do(ctx)
		}),
		printCDPCookies(driverOptions, "Cookies set"),
	)

	if err != nil {
		return nil, err
	}

	return strings.NewReader(res), nil
}

// click all xpaths listed in the scraper config
func setCDPClicks(driverOptions scraperDriverOptions) chromedp.Tasks {
	var tasks chromedp.Tasks
	for _, click := range driverOptions.Clicks { // for each click element find the node from the xpath and add a click action
		if click.XPath != "" {
			xpath := click.XPath
			waitDuration := scrapeDefaultSleep
			if click.Sleep > 0 {
				waitDuration = time.Duration(click.Sleep) * time.Second
			}

			action := chromedp.ActionFunc(func(ctx context.Context) error {
				var nodes []*cdp.Node
				if err := chromedp.Nodes(xpath, &nodes, chromedp.AtLeast(0)).Do(ctx); err != nil {
					logger.Debugf("Error %s looking for click xpath %s.\n", err, xpath)
					return err
				}
				if len(nodes) == 0 {
					logger.Debugf("Click xpath %s not found in page.\n", xpath)
					return nil
				}
				logger.Debugf("Clicking %s\n", xpath)
				return chromedp.MouseClickNode(nodes[0]).Do(ctx)
			})

			tasks = append(tasks, action)
			tasks = append(tasks, chromedp.Sleep(waitDuration))
		}

	}
	return tasks
}

// getRemoteCDPWSAddress returns the complete remote address that is required to access the cdp instance
func getRemoteCDPWSAddress(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("CDP: %s returned HTTP status %d", url, resp.StatusCode)
	}

	var result map[string]interface{}
	var json = jsoniter.ConfigCompatibleWithStandardLibrary
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("CDP: %s did not return a CDP version response: %w", url, err)
	}
	remote, ok := result["webSocketDebuggerUrl"].(string)
	if !ok || remote == "" {
		return "", fmt.Errorf("CDP: %s did not return a webSocketDebuggerUrl", url)
	}
	logger.Debugf("Remote cdp instance found %s", remote)
	return remote, nil
}

// resolveRemoteCDP turns a remote http(s):// or ws:// CDP path into the
// websocket address to connect to.
func resolveRemoteCDP(ctx context.Context, cdpPath string) (string, error) {
	remote := cdpPath

	// -------------------------------------------------------------------
	// #1023
	// when chromium is listening over RDP it only accepts requests
	// with host headers that are either IPs or `localhost`
	cdpURL, err := url.Parse(remote)
	if err != nil {
		return "", fmt.Errorf("failed to parse CDP Path: %v", err)
	}
	hostname := cdpURL.Hostname()
	if hostname != "localhost" {
		if net.ParseIP(hostname) == nil { // not an IP
			addr, err := net.LookupIP(hostname)
			if err != nil || len(addr) == 0 { // can not resolve to IP
				return "", fmt.Errorf("CDP: hostname <%s> can not be resolved", hostname)
			}
			if len(addr[0]) == 0 { // nil IP
				return "", fmt.Errorf("CDP: hostname <%s> resolved to nil", hostname)
			}
			// addr is a valid IP
			// replace the host part of the cdpURL with the IP
			setCDPHost(cdpURL, addr[0])
			// use that for remote
			remote = cdpURL.String()
		}
	}
	// --------------------------------------------------------------------

	// if CDPPath is http(s) then we need to get the websocket URL
	if isHTTPCDPPath(cdpPath) {
		remote, err = getRemoteCDPWSAddress(ctx, remote)
		if err != nil {
			return "", err
		}
	}

	return remote, nil
}

func setCDPHost(cdpURL *url.URL, ip net.IP) {
	if port := cdpURL.Port(); port != "" {
		cdpURL.Host = net.JoinHostPort(ip.String(), port)
	} else if ip.To4() == nil {
		cdpURL.Host = "[" + ip.String() + "]"
	} else {
		cdpURL.Host = ip.String()
	}
}

// isJSONMimeType reports whether mimeType indicates JSON content.
func isJSONMimeType(mimeType string) bool {
	mimeType, _, _ = strings.Cut(mimeType, ";")
	mimeType = strings.TrimSpace(strings.ToLower(mimeType))

	return mimeType == "application/json" ||
		strings.HasSuffix(mimeType, "+json") ||
		mimeType == "text/json"
}

// jsonDocumentTracker records the main frame's latest Document response and
// whether it was JSON, ignoring iframes. "Latest" lets this follow redirects
// and challenge pages to wherever they land. Mutex-guarded: markDocument
// runs on chromedp's event goroutine, the rest on the action sequence.
type jsonDocumentTracker struct {
	mutex       sync.Mutex
	mainFrameID cdp.FrameID
	requestID   network.RequestID
	isJSON      bool
}

// setMainFrame sets the frame ID markDocument should track.
func (t *jsonDocumentTracker) setMainFrame(id cdp.FrameID) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	t.mainFrameID = id
}

// markDocument overwrites the tracked document if frameID is the main frame.
func (t *jsonDocumentTracker) markDocument(frameID cdp.FrameID, requestID network.RequestID, mimeType string) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	if t.mainFrameID == "" || frameID != t.mainFrameID {
		return
	}
	t.requestID = requestID
	t.isJSON = isJSONMimeType(mimeType)
}

// mainDocument returns the main document's request ID and whether it was
// JSON.
func (t *jsonDocumentTracker) mainDocument() (network.RequestID, bool) {
	t.mutex.Lock()
	defer t.mutex.Unlock()

	return t.requestID, t.isJSON
}

func cdpHeaders(driverOptions scraperDriverOptions) map[string]interface{} {
	headers := map[string]interface{}{}
	if driverOptions.Headers != nil {
		for _, h := range driverOptions.Headers {
			if h.Key != "" {
				headers[h.Key] = h.Value
				logger.Debugf("[scraper] adding header <%s:%s>", h.Key, h.Value)
			}
		}
	}
	return headers
}

func proxyUsesAuth(proxyUrl string) bool {
	if proxyUrl == "" {
		return false
	}
	matches := proxyAuthRE.FindAllStringSubmatch(proxyUrl, -1)
	if matches != nil {
		split := matches[0]
		return len(split) == 0 || (len(split) > 5 && split[3] != "")
	}

	return false
}

func splitProxyAuth(proxyUrl string) (string, string, string) {
	if proxyUrl == "" {
		return "", "", ""
	}
	matches := proxyAuthRE.FindAllStringSubmatch(proxyUrl, -1)

	if matches != nil && len(matches[0]) > 5 {
		split := matches[0]
		return split[1] + split[5], split[3], split[4]
	}

	return proxyUrl, "", ""
}

const cdpValidateTimeout = 15 * time.Second

// ValidateCDPPath checks that a Chrome CDP path can be used the way CDP
// scrapers would use it. Remote http(s):// and ws:// paths are resolved and
// connected to. A local path is only looked up, not started. On success it
// returns a message describing what was checked.
func ValidateCDPPath(ctx context.Context, cdpPath string) (string, error) {
	cdpPath = strings.TrimSpace(cdpPath)
	if cdpPath == "" {
		return "No CDP path set. Chrome will be looked for in its default install locations when a scraper needs it.", nil
	}

	if !isHTTPCDPPath(cdpPath) && !isWSCDPPath(cdpPath) {
		found, err := exec.LookPath(cdpPath)
		if err != nil {
			return "", fmt.Errorf("chrome executable not found: %w", err)
		}
		return fmt.Sprintf("Found Chrome executable at %s. It is started when a scraper needs it.", found), nil
	}

	ctx, cancel := context.WithTimeout(ctx, cdpValidateTimeout)
	defer cancel()

	remote, err := resolveRemoteCDP(ctx, cdpPath)
	if err != nil {
		return "", err
	}

	allocCtx, cancelAlloc := chromedp.NewRemoteAllocator(ctx, remote)
	defer cancelAlloc()
	browserCtx, cancelBrowser := chromedp.NewContext(allocCtx)
	defer cancelBrowser()

	// running with no actions connects to the browser and opens a tab,
	// which is closed again when browserCtx is cancelled
	if err := chromedp.Run(browserCtx); err != nil {
		return "", fmt.Errorf("could not connect to CDP at %s: %w", remote, err)
	}

	return fmt.Sprintf("Connected to Chrome at %s", remote), nil
}
