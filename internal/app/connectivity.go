package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"solian/internal/network"
	"solian/locales"

	"src.solsynth.dev/islandui/iuf/blueprints/iui"
	"src.solsynth.dev/islandui/iuf/icons"
	s "src.solsynth.dev/islandui/iuf/style"
	"src.solsynth.dev/islandui/iuf/ui"
)

// Route kind for the connectivity self-check and Cloudflare IP speed test
// page. pages.go dispatches it to connectivityPage.
const (
	// connectivitySelfCheckAttempts mirrors Solian's runCheckAverage: three
	// probes per target, averaged over the successful ones.
	connectivitySelfCheckAttempts = 3
	// connectivitySelfCheckTimeout bounds one normal connectivity probe.
	connectivitySelfCheckTimeout = 10 * time.Second

	// Cloudflare edge IP speed test bounds (Solian's settings, capped so the
	// scan stays short and cheap: fewer candidates, fewer targets and a
	// bounded download).
	connectivityCFPort             = 443
	connectivityCFCandidateLimit   = 32
	connectivityCFConcurrency      = 8
	connectivityCFTCPAttempts      = 2
	connectivityCFTCPTimeout       = 2 * time.Second
	connectivityCFHTTPTimeout      = 5 * time.Second
	connectivityCFHTTPTargets      = 8
	connectivityCFDownloadTimeout  = 4 * time.Second
	connectivityCFDownloadTargets  = 3
	connectivityCFDownloadMaxBytes = 2 << 20 // 2 MiB read cap per download
	connectivityCFDownloadURL      = "https://speed.cloudflare.com/__down?bytes=1048576"

	connectivityPhaseIdle     = "idle"
	connectivityPhaseTCP      = "tcp"
	connectivityPhaseHTTP     = "http"
	connectivityPhaseDownload = "download"
	connectivityPhaseComplete = "complete"
	connectivityPhaseError    = "error"

	connectivityUserAgent = "SolianNext/0.1 (IUF)"
)

// errConnectivityNoReachable reports that no candidate answered the TCP probe.
var errConnectivityNoReachable = errors.New("no reachable Cloudflare IPs")

// Cloudflare's published IPv4 and IPv6 edge ranges, from Solian's
// cf_ip_speed_test.dart (the same list as cloudflare.com/ips-v4 and ips-v6).
var connectivityCFIPv4Ranges = []string{
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
}

var connectivityCFIPv6Ranges = []string{
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
}

// connectivityProber runs the network probes behind the connectivity page.
// The page takes one so tests can substitute a deterministic stub and never
// touch the network.
type connectivityProber interface {
	// ProbeHTTP fetches endpoint and returns its status code and the time
	// until the response arrived. A non-nil error means no response arrived.
	ProbeHTTP(ctx context.Context, endpoint string) (status int, latency time.Duration, err error)
	// TCPPing dials ip:port once and reports whether it connected.
	TCPPing(ctx context.Context, ip string, port int) (latency time.Duration, ok bool)
	// HTTPPing sends an HTTP request to targetURL through ip:port, using host
	// for SNI, and reports the colo and status on a reachable response.
	HTTPPing(ctx context.Context, ip, host string, port int, targetURL string) (latency time.Duration, colo string, status int, ok bool)
	// Download fetches targetURL through ip:port, reading at most maxBytes,
	// and reports the measured throughput in MiB/s.
	Download(ctx context.Context, ip, host string, port int, targetURL string, maxBytes int64) (mbps float64, ok bool)
}

// connectivityHTTPProber is the production prober over net/http.
type connectivityHTTPProber struct{}

// openConnectivity pushes the connectivity self-check and speed test page.
func (a *App) openConnectivity() { a.pushRoute(pathConnectivity) }

// connectivitySelfCheckTarget is one endpoint the self-check probes.
type connectivitySelfCheckTarget struct {
	Host string
	URL  string
}

// connectivityProbeSample is the outcome of one ProbeHTTP attempt.
type connectivityProbeSample struct {
	StatusCode int
	Latency    time.Duration
	Err        error
}

// connectivitySelfCheckResult aggregates a target's attempts, matching
// Solian's _SelfCheckResult.
type connectivitySelfCheckResult struct {
	Label      string
	Attempts   int
	Successes  int
	AvgLatency time.Duration
	LastStatus int
	Detail     string
}

// connectivityCFResult is one candidate's progress through the Cloudflare IP
// speed test, from Solian's CfIpTestResult.
type connectivityCFResult struct {
	IP           string
	IPv6         bool
	TCPLatency   time.Duration
	TCPSent      int
	TCPReceived  int
	HTTPLatency  time.Duration
	HTTPOK       bool
	HTTPStatus   int
	Colo         string
	DownloadMBps float64
	DownloadOK   bool
}

// connectivityScanProgress is how far a scan stage has advanced.
type connectivityScanProgress struct {
	Current int
	Total   int
}

// connectivityScanEvent is one progress report from a speed test scan.
type connectivityScanEvent struct {
	Phase     string
	Progress  connectivityScanProgress
	CurrentIP string
	// Results is a snapshot of the table when a stage produced some.
	Results []connectivityCFResult
}

// connectivityScanOptions configures one Cloudflare IP speed test scan.
type connectivityScanOptions struct {
	Candidates       []string
	Host             string
	Port             int
	HTTPURL          string
	DownloadURL      string
	TCPAttempts      int
	HTTPTargets      int
	DownloadTargets  int
	DownloadMaxBytes int64
	Concurrency      int
}

var connectivityColoPattern = regexp.MustCompile("[A-Z]{3}")

// connectivityParseServerURL parses a server setting, defaulting the scheme
// to https and the value to Solian's public server.
func connectivityParseServerURL(server string) (*url.URL, bool) {
	raw := strings.TrimSpace(server)
	if raw == "" {
		raw = network.DefaultServer
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return nil, false
	}
	return u, true
}

// connectivitySelfCheckTargets builds the self-check probe for the configured
// server: the server origin's root, as Solian's ConnectivitySelfCheckScreen
// does when no IP override is configured.
func connectivitySelfCheckTargets(server string) []connectivitySelfCheckTarget {
	u, ok := connectivityParseServerURL(server)
	if !ok {
		u, _ = url.Parse(network.DefaultServer)
	}
	scheme := u.Scheme
	if scheme != "http" && scheme != "https" {
		scheme = "https"
	}
	authority := u.Hostname()
	if port := u.Port(); port != "" {
		authority = net.JoinHostPort(u.Hostname(), port)
	}
	return []connectivitySelfCheckTarget{{
		Host: u.Hostname(),
		URL:  scheme + "://" + authority + "/",
	}}
}

// connectivityScanTarget picks the Cloudflare edge host and URL the speed
// test probes through each IP: the server's host when it is served over
// https, otherwise Cloudflare's own speed endpoint host.
func connectivityScanTarget(server string) (host, httpURL string) {
	if u, ok := connectivityParseServerURL(server); ok && u.Scheme == "https" && u.Hostname() != "" {
		return u.Hostname(), "https://" + u.Hostname() + "/"
	}
	return "speed.cloudflare.com", "https://speed.cloudflare.com/"
}

// connectivityAggregateAttempts averages the successful samples of one
// target, matching Solian's runCheckAverage semantics: the status is the last
// sample's status, the detail keeps the last error when nothing succeeded.
func connectivityAggregateAttempts(label string, samples []connectivityProbeSample) connectivitySelfCheckResult {
	res := connectivitySelfCheckResult{Label: label, Attempts: len(samples)}
	var total time.Duration
	for _, sample := range samples {
		res.LastStatus = sample.StatusCode
		if sample.Err == nil {
			res.Successes++
			total += sample.Latency
		} else {
			res.Detail = sample.Err.Error()
		}
	}
	if res.Successes > 0 {
		res.AvgLatency = total / time.Duration(res.Successes)
		res.Detail = ""
	}
	return res
}

// connectivityExtractColo reads the Cloudflare colo code from response
// headers, mirroring Solian's _extractColo.
func connectivityExtractColo(header http.Header) string {
	if strings.Contains(strings.ToLower(header.Get("Server")), "cloudflare") {
		if colo := connectivityColoPattern.FindString(header.Get("Cf-Ray")); colo != "" {
			return colo
		}
	}
	return connectivityColoPattern.FindString(header.Get("X-Amz-Cf-Pop"))
}

// connectivityCFMetrics formats one result row's latency and throughput line,
// as Solian's _ResultsView renders under each IP.
func connectivityCFMetrics(res connectivityCFResult) string {
	parts := []string{fmt.Sprintf("%d ms TCP", res.TCPLatency.Milliseconds())}
	if res.HTTPOK {
		parts = append(parts, fmt.Sprintf("%d ms HTTP", res.HTTPLatency.Milliseconds()))
	}
	if res.Colo != "" {
		parts = append(parts, res.Colo)
	}
	if res.DownloadOK {
		parts = append(parts, fmt.Sprintf("%.2f MB/s", res.DownloadMBps))
	}
	return strings.Join(parts, " · ")
}

// connectivityCFCandidates samples up to limit probe targets spread across
// the Cloudflare IPv4 and IPv6 ranges. Solian picks one random address per
// /24 block; this keeps that sampling but selects indexes deterministically
// and caps the count so the scan makes bounded requests.
func connectivityCFCandidates(v4Ranges, v6Ranges []string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	v4Pools := make([][]string, 0, len(v4Ranges))
	for _, cidr := range v4Ranges {
		if pool := connectivityIPv4RangePool(cidr); len(pool) > 0 {
			v4Pools = append(v4Pools, pool)
		}
	}
	v6Pools := make([][]string, 0, len(v6Ranges))
	for _, cidr := range v6Ranges {
		if pool := connectivityIPv6RangePool(cidr); len(pool) > 0 {
			v6Pools = append(v6Pools, pool)
		}
	}
	if len(v4Pools) == 0 && len(v6Pools) == 0 {
		return nil
	}
	v4Slots, v6Slots := 0, 0
	switch {
	case len(v4Pools) == 0:
		v6Slots = limit
	case len(v6Pools) == 0:
		v4Slots = limit
	default:
		v4Slots = limit / 2
		v6Slots = limit - v4Slots
	}
	v4 := connectivitySpreadCandidates(v4Pools, v4Slots)
	v6 := connectivitySpreadCandidates(v6Pools, v6Slots)
	return connectivityInterleave(v4, v6)
}

// connectivitySpreadCandidates picks slots candidates evenly across pools,
// giving every range its share before sampling deeper.
func connectivitySpreadCandidates(pools [][]string, slots int) []string {
	if slots <= 0 || len(pools) == 0 {
		return nil
	}
	active := make([][]string, 0, len(pools))
	for _, pool := range pools {
		if len(pool) > 0 {
			active = append(active, pool)
		}
	}
	if len(active) == 0 {
		return nil
	}
	out := make([]string, 0, slots)
	base := slots / len(active)
	rem := slots % len(active)
	for i, pool := range active {
		quota := base
		if i < rem {
			quota++
		}
		if quota > len(pool) {
			quota = len(pool)
		}
		for j := range quota {
			idx := (2*j + 1) * len(pool) / (2 * quota)
			if idx >= len(pool) {
				idx = len(pool) - 1
			}
			out = append(out, pool[idx])
		}
	}
	return out
}

func connectivityInterleave(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	n := max(len(a), len(b))
	for i := 0; i < n; i++ {
		if i < len(a) {
			out = append(out, a[i])
		}
		if i < len(b) {
			out = append(out, b[i])
		}
	}
	return out
}

// connectivityIPv4RangePool returns one candidate per /24 block in cidr,
// mirroring Solian's _generateReferenceStyleIpv4 with deterministic host
// octets.
func connectivityIPv4RangePool(cidr string) []string {
	prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil || !prefix.Addr().Is4() {
		return nil
	}
	prefix = prefix.Masked()
	addr := prefix.Addr().As4()
	start := uint32(addr[0])<<24 | uint32(addr[1])<<16 | uint32(addr[2])<<8 | uint32(addr[3])
	hostBits := 32 - prefix.Bits()
	if hostBits <= 0 {
		return []string{prefix.Addr().String()}
	}
	if hostBits < 8 {
		return []string{connectivityFormatIPv4(start + 1)}
	}
	count := uint64(1) << hostBits
	pool := make([]string, 0, count/256)
	for off := uint64(0); off < count; off += 256 {
		block := start + uint32(off)
		host := uint32(((off>>8)*2654435761+1013904223)%254) + 1
		pool = append(pool, connectivityFormatIPv4(block+host))
	}
	return pool
}

func connectivityFormatIPv4(v uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

// connectivityIPv6RangePool returns deterministic host variants inside cidr.
// Every published Cloudflare IPv6 range is /32 or wider, so varying the last
// four bytes stays inside the network.
func connectivityIPv6RangePool(cidr string) []string {
	prefix, err := netip.ParsePrefix(strings.TrimSpace(cidr))
	if err != nil || !prefix.Addr().Is6() || prefix.Bits() > 96 {
		return nil
	}
	base := prefix.Masked().Addr().As16()
	pool := make([]string, 0, 16)
	for i := uint32(1); i <= 16; i++ {
		addr := base
		v := i * 0x9e3779b9
		addr[12] = byte(v >> 24)
		addr[13] = byte(v >> 16)
		addr[14] = byte(v >> 8)
		addr[15] = byte(v)
		pool = append(pool, netip.AddrFrom16(addr).String())
	}
	return pool
}

// ProbeHTTP implements connectivityProber for the plain connectivity check.
func (connectivityHTTPProber) ProbeHTTP(ctx context.Context, endpoint string) (int, time.Duration, error) {
	reqCtx, cancel := context.WithTimeout(ctx, connectivitySelfCheckTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", connectivityUserAgent)
	client := &http.Client{Timeout: connectivitySelfCheckTimeout}
	defer client.CloseIdleConnections()
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return 0, latency, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	return resp.StatusCode, latency, nil
}

// TCPPing implements connectivityProber: one TCP dial to ip:port.
func (connectivityHTTPProber) TCPPing(ctx context.Context, ip string, port int) (time.Duration, bool) {
	dialCtx, cancel := context.WithTimeout(ctx, connectivityCFTCPTimeout)
	defer cancel()
	dialer := net.Dialer{}
	start := time.Now()
	conn, err := dialer.DialContext(dialCtx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return 0, false
	}
	latency := time.Since(start)
	_ = conn.Close()
	return latency, true
}

// httpPingTransport dials ip:port instead of resolving the URL's host, and
// trusts the certificate the way Solian's IP override does (the probe runs
// against an explicit edge IP with the server host as SNI).
func httpPingTransport(ip, host string, port int) *http.Transport {
	return &http.Transport{
		Proxy:                 nil,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     false,
		TLSClientConfig:       &tls.Config{ServerName: host, InsecureSkipVerify: true}, // #nosec G402 -- probes an explicit IP override target
		ResponseHeaderTimeout: connectivityCFHTTPTimeout,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: connectivityCFTCPTimeout}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ip, strconv.Itoa(port)))
		},
	}
}

func connectivityNoRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// HTTPPing implements connectivityProber: one HTTP request through ip.
func (connectivityHTTPProber) HTTPPing(ctx context.Context, ip, host string, port int, targetURL string) (time.Duration, string, int, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, connectivityCFHTTPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, "", 0, false
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", connectivityUserAgent)
	transport := httpPingTransport(ip, host, port)
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		Timeout:       connectivityCFHTTPTimeout,
		CheckRedirect: connectivityNoRedirect,
	}
	start := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(start)
	if err != nil {
		return 0, "", 0, false
	}
	colo := connectivityExtractColo(resp.Header)
	status := resp.StatusCode
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	ok := status == http.StatusOK || status == http.StatusMovedPermanently || status == http.StatusFound
	if !ok {
		return latency, colo, status, false
	}
	return latency, colo, status, true
}

// Download implements connectivityProber: a bounded download through ip.
func (connectivityHTTPProber) Download(ctx context.Context, ip, host string, port int, targetURL string, maxBytes int64) (float64, bool) {
	reqCtx, cancel := context.WithTimeout(ctx, connectivityCFDownloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", connectivityUserAgent)
	transport := httpPingTransport(ip, host, port)
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport:     transport,
		Timeout:       connectivityCFDownloadTimeout,
		CheckRedirect: connectivityNoRedirect,
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, false
	}
	reader := io.Reader(resp.Body)
	if maxBytes > 0 {
		reader = io.LimitReader(resp.Body, maxBytes)
	}
	n, _ := io.Copy(io.Discard, reader)
	elapsed := time.Since(start)
	if n <= 0 || elapsed <= 0 {
		return 0, false
	}
	return float64(n) / (1024 * 1024) / elapsed.Seconds(), true
}

// connectivityRunScan runs the Cloudflare IP speed test in stages: TCP ping
// every candidate, HTTP ping the best few through their IP, then download
// through the lowest-latency HTTP targets. Every stage is bounded and
// cancellable, and emit receives progress snapshots.
func connectivityRunScan(ctx context.Context, prober connectivityProber, opts connectivityScanOptions, emit func(connectivityScanEvent)) ([]connectivityCFResult, error) {
	total := len(opts.Candidates)
	if total == 0 {
		return nil, errConnectivityNoReachable
	}
	concurrency := opts.Concurrency
	if concurrency < 1 {
		concurrency = 1
	}
	tcpAttempts := opts.TCPAttempts
	if tcpAttempts < 1 {
		tcpAttempts = 1
	}
	report := func(phase string, current, stageTotal int, currentIP string, results []connectivityCFResult) {
		if emit == nil {
			return
		}
		emit(connectivityScanEvent{
			Phase:     phase,
			Progress:  connectivityScanProgress{Current: current, Total: stageTotal},
			CurrentIP: currentIP,
			Results:   results,
		})
	}

	// Stage 1: TCP ping each candidate and keep the reachable ones.
	tcpResults := make([]connectivityCFResult, 0, total)
	done := 0
	for start := 0; start < total; start += concurrency {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := min(start+concurrency, total)
		batch := opts.Candidates[start:end]
		batchResults := make([]connectivityCFResult, len(batch))
		var wg sync.WaitGroup
		for i, ip := range batch {
			wg.Add(1)
			go func(i int, ip string) {
				defer wg.Done()
				batchResults[i] = connectivityTCPPingCandidate(ctx, prober, ip, opts.Port, tcpAttempts)
			}(i, ip)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, res := range batchResults {
			if res.TCPReceived > 0 {
				tcpResults = append(tcpResults, res)
			}
		}
		done = end
		report(connectivityPhaseTCP, done, total, batch[len(batch)-1], nil)
	}
	if len(tcpResults) == 0 {
		return nil, errConnectivityNoReachable
	}
	sort.SliceStable(tcpResults, func(i, j int) bool {
		if tcpResults[i].TCPLatency != tcpResults[j].TCPLatency {
			return tcpResults[i].TCPLatency < tcpResults[j].TCPLatency
		}
		return tcpResults[i].IP < tcpResults[j].IP
	})

	// Stage 2: HTTP ping the best TCP candidates through their IP.
	httpTargets := tcpResults
	if opts.HTTPTargets > 0 && len(httpTargets) > opts.HTTPTargets {
		httpTargets = httpTargets[:opts.HTTPTargets]
	}
	httpResults := make([]connectivityCFResult, 0, len(httpTargets))
	for start := 0; start < len(httpTargets); start += concurrency {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := min(start+concurrency, len(httpTargets))
		batch := httpTargets[start:end]
		batchResults := make([]connectivityCFResult, len(batch))
		var wg sync.WaitGroup
		for i := range batch {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				res := batch[i]
				latency, colo, status, ok := prober.HTTPPing(ctx, res.IP, opts.Host, opts.Port, opts.HTTPURL)
				if ok {
					res.HTTPOK = true
					res.HTTPLatency = latency
					res.HTTPStatus = status
					res.Colo = colo
				}
				batchResults[i] = res
			}(i)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, res := range batchResults {
			if res.HTTPOK {
				httpResults = append(httpResults, res)
			}
		}
		done = end
		report(connectivityPhaseHTTP, done, len(httpTargets), batch[len(batch)-1].IP, connectivityScanSnapshot(httpResults, tcpResults))
	}
	sort.SliceStable(httpResults, func(i, j int) bool {
		if httpResults[i].HTTPLatency != httpResults[j].HTTPLatency {
			return httpResults[i].HTTPLatency < httpResults[j].HTTPLatency
		}
		return httpResults[i].IP < httpResults[j].IP
	})

	// Stage 3: bounded download through the best HTTP targets, at most two
	// at a time so they do not starve each other's measurement.
	downloadTargets := httpResults
	if opts.DownloadTargets > 0 && len(downloadTargets) > opts.DownloadTargets {
		downloadTargets = downloadTargets[:opts.DownloadTargets]
	}
	downloadWorkers := min(concurrency, 2)
	downloadResults := make([]connectivityCFResult, 0, len(downloadTargets))
	for start := 0; start < len(downloadTargets); start += downloadWorkers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := min(start+downloadWorkers, len(downloadTargets))
		batch := downloadTargets[start:end]
		batchResults := make([]connectivityCFResult, len(batch))
		var wg sync.WaitGroup
		for i := range batch {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				res := batch[i]
				speed, ok := prober.Download(ctx, res.IP, opts.Host, opts.Port, opts.DownloadURL, opts.DownloadMaxBytes)
				if ok && speed > 0 {
					res.DownloadOK = true
					res.DownloadMBps = speed
				}
				batchResults[i] = res
			}(i)
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		for _, res := range batchResults {
			if res.DownloadOK {
				downloadResults = append(downloadResults, res)
			}
		}
		done = end
		report(connectivityPhaseDownload, done, len(downloadTargets), batch[len(batch)-1].IP, connectivityScanSnapshot(downloadResults, connectivityScanSnapshot(httpResults, tcpResults)))
	}
	sort.SliceStable(downloadResults, func(i, j int) bool {
		if downloadResults[i].DownloadMBps != downloadResults[j].DownloadMBps {
			return downloadResults[i].DownloadMBps > downloadResults[j].DownloadMBps
		}
		return downloadResults[i].IP < downloadResults[j].IP
	})

	// Fastest measured result wins; fall back to HTTP, then TCP, so a run
	// that cannot complete earlier stages still shows reachable IPs.
	final := tcpResults
	if len(httpResults) > 0 {
		final = httpResults
	}
	if len(downloadResults) > 0 {
		final = downloadResults
	}
	out := connectivityCloneResults(final)
	report(connectivityPhaseComplete, len(out), len(out), "", out)
	return out, nil
}

// connectivityTCPPingCandidate dials ip tcpAttempts times and averages the
// successful dials, like Solian's _tcpPingIp.
func connectivityTCPPingCandidate(ctx context.Context, prober connectivityProber, ip string, port, tcpAttempts int) connectivityCFResult {
	res := connectivityCFResult{IP: ip, IPv6: strings.Contains(ip, ":")}
	var totalLatency time.Duration
	for range tcpAttempts {
		if ctx.Err() != nil {
			break
		}
		latency, ok := prober.TCPPing(ctx, ip, port)
		res.TCPSent++
		if ok {
			res.TCPReceived++
			totalLatency += latency
		}
	}
	if res.TCPReceived > 0 {
		res.TCPLatency = totalLatency / time.Duration(res.TCPReceived)
	}
	return res
}

// connectivityScanSnapshot prefers the further stage's snapshot when it has
// rows, so the table never jumps back to an earlier, smaller stage.
func connectivityScanSnapshot(preferred, fallback []connectivityCFResult) []connectivityCFResult {
	if len(preferred) > 0 {
		return connectivityCloneResults(preferred)
	}
	if len(fallback) > 0 {
		return connectivityCloneResults(fallback)
	}
	return nil
}

func connectivityCloneResults(in []connectivityCFResult) []connectivityCFResult {
	if in == nil {
		return nil
	}
	return append([]connectivityCFResult(nil), in...)
}

// connectivityPageState is the page's model: signals, the injected prober,
// and the target list. The page takes a prober so tests can run it without
// touching the network.
type connectivityPageState struct {
	app    *App
	c      *ui.Context
	wide   func() bool
	prober connectivityProber
	ctx    context.Context
	cancel context.CancelFunc

	targets []connectivitySelfCheckTarget

	selfRunning *ui.Signal[bool]
	selfResults *ui.Signal[[]connectivitySelfCheckResult]
	selfGen     int

	cfPhase     *ui.Signal[string]
	cfRunning   *ui.Signal[bool]
	cfProgress  *ui.Signal[connectivityScanProgress]
	cfCurrentIP *ui.Signal[string]
	cfResults   *ui.Signal[[]connectivityCFResult]
	cfErr       *ui.Signal[string]
	cfGen       int
	cfCancel    context.CancelFunc
	cfOptions   connectivityScanOptions
}

// connectivityPage renders the connectivity self-check and Cloudflare IP
// speed test page with the production prober.
func (a *App) connectivityPage(wide func() bool) {
	a.connectivityPageWith(wide, connectivityHTTPProber{})
}

// connectivityPageWith renders the page with an injected prober; tests pass
// a stub so no probe reaches the network.
func (a *App) connectivityPageWith(wide func() bool, prober connectivityProber) {
	if prober == nil {
		prober = connectivityHTTPProber{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	host, httpURL := connectivityScanTarget(a.session.server)
	st := &connectivityPageState{
		app:         a,
		c:           ui.Current(),
		wide:        wide,
		prober:      prober,
		ctx:         ctx,
		cancel:      cancel,
		targets:     connectivitySelfCheckTargets(a.session.server),
		selfRunning: ui.NewSignal(false),
		selfResults: ui.NewSignalFunc[[]connectivitySelfCheckResult](nil, nil),
		cfPhase:     ui.NewSignal(connectivityPhaseIdle),
		cfRunning:   ui.NewSignal(false),
		cfProgress:  ui.NewSignal(connectivityScanProgress{}),
		cfCurrentIP: ui.NewSignal(""),
		cfResults:   ui.NewSignalFunc[[]connectivityCFResult](nil, nil),
		cfErr:       ui.NewSignal(""),
		cfOptions: connectivityScanOptions{
			Candidates:       connectivityCFCandidates(connectivityCFIPv4Ranges, connectivityCFIPv6Ranges, connectivityCFCandidateLimit),
			Host:             host,
			Port:             connectivityCFPort,
			HTTPURL:          httpURL,
			DownloadURL:      connectivityCFDownloadURL,
			TCPAttempts:      connectivityCFTCPAttempts,
			HTTPTargets:      connectivityCFHTTPTargets,
			DownloadTargets:  connectivityCFDownloadTargets,
			DownloadMaxBytes: connectivityCFDownloadMaxBytes,
			Concurrency:      connectivityCFConcurrency,
		},
	}
	st.render()
}

// runSelfCheck probes every target connectivitySelfCheckAttempts times in the
// background and publishes the aggregated results.
func (st *connectivityPageState) runSelfCheck() {
	if st.selfRunning.Peek() {
		return
	}
	st.selfGen++
	gen := st.selfGen
	st.selfRunning.Set(true)
	targets := st.targets
	go func() {
		results := make([]connectivitySelfCheckResult, 0, len(targets))
		for _, target := range targets {
			if st.ctx.Err() != nil {
				return
			}
			samples := make([]connectivityProbeSample, 0, connectivitySelfCheckAttempts)
			for range connectivitySelfCheckAttempts {
				if st.ctx.Err() != nil {
					return
				}
				status, latency, err := st.prober.ProbeHTTP(st.ctx, target.URL)
				samples = append(samples, connectivityProbeSample{StatusCode: status, Latency: latency, Err: err})
			}
			label := locales.ConnectivitySelfCheckTarget(target.Host)
			results = append(results, connectivityAggregateAttempts(label, samples))
		}
		st.c.Post(func() {
			if gen != st.selfGen {
				return
			}
			st.selfRunning.Set(false)
			st.selfResults.Set(results)
		})
	}()
}

// stopCFScan cancels the running Cloudflare IP scan, if any.
func (st *connectivityPageState) stopCFScan() {
	if st.cfCancel != nil {
		st.cfCancel()
	}
}

// startCFScan runs the Cloudflare IP speed test in the background, posting
// stage progress and the final table to the page.
func (st *connectivityPageState) startCFScan() {
	if st.cfRunning.Peek() {
		return
	}
	st.stopCFScan()
	st.cfGen++
	gen := st.cfGen
	scanCtx, cancel := context.WithCancel(st.ctx)
	st.cfCancel = cancel
	st.cfRunning.Set(true)
	st.cfErr.Set("")
	st.cfResults.Set(nil)
	st.cfProgress.Set(connectivityScanProgress{})
	st.cfCurrentIP.Set("")
	st.cfPhase.Set(connectivityPhaseTCP)
	opts := st.cfOptions
	go func() {
		defer cancel()
		results, err := connectivityRunScan(scanCtx, st.prober, opts, func(ev connectivityScanEvent) {
			st.c.Post(func() {
				if gen != st.cfGen {
					return
				}
				st.cfPhase.Set(ev.Phase)
				st.cfProgress.Set(ev.Progress)
				st.cfCurrentIP.Set(ev.CurrentIP)
				if ev.Results != nil {
					st.cfResults.Set(ev.Results)
				}
			})
		})
		st.c.Post(func() {
			if gen != st.cfGen {
				return
			}
			st.cfRunning.Set(false)
			st.cfCancel = nil
			st.cfCurrentIP.Set("")
			switch {
			case err == nil:
				st.cfResults.Set(results)
				st.cfPhase.Set(connectivityPhaseComplete)
			case errors.Is(err, context.Canceled):
				st.cfPhase.Set(connectivityPhaseIdle)
			case errors.Is(err, errConnectivityNoReachable):
				st.cfErr.Set(locales.CfIpSpeedTestNoResults())
				st.cfPhase.Set(connectivityPhaseError)
			default:
				st.cfErr.Set(err.Error())
				st.cfPhase.Set(connectivityPhaseError)
			}
		})
	}()
}

// connectivityPhaseLabel names a scan phase for the progress header.
func connectivityPhaseLabel(phase string) string {
	switch phase {
	case connectivityPhaseTCP:
		return locales.PhaseTcpPing()
	case connectivityPhaseHTTP:
		return locales.PhaseHttpPing()
	case connectivityPhaseDownload:
		return locales.PhaseDownload()
	case connectivityPhaseComplete:
		return locales.PhaseComplete()
	default:
		return locales.CfIpSpeedTest()
	}
}

// render builds the page: a shared subpage header and a centred scrolling
// column holding the self-check panel and the Cloudflare IP speed test panel.
func (st *connectivityPageState) render() {
	ui.OnCleanup(func() {
		st.stopCFScan()
		st.cancel()
	})
	maxWidth := float32(640)
	if st.wide != nil && st.wide() {
		maxWidth = 920
	}
	page := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(iui.Base100),
	))
	page.Children(func() {
		st.app.subPageHeader(locales.ConnectivitySelfCheck(), iui.GlyphIcon(icons.MaterialDns), nil)
		host := ui.Box().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center)))
		host.Children(func() {
			col := ui.Column().Style(s.Of(
				s.Width(s.Fill), s.MaxWidth(maxWidth), s.Height(s.Fill), s.MinHeight(0),
				s.PaddingX(12),
			))
			col.Children(func() {
				sv := iui.ScrollView(iui.ScrollOptions{Extent: 24, Color: iui.Base100}, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(16), s.Padding(4, 0, 32, 0))).Children(func() {
						st.selfCheckPanel()
						st.speedTestPanel()
					})
				})
				sv.Style(s.Of(s.Grow(1), s.MinHeight(0)))
			})
		})
	})
}

// selfCheckPanel renders the connectivity self-check: the probed server, the
// run control, and the per-target result cards.
func (st *connectivityPageState) selfCheckPanel() {
	iui.ConsolePanel(iui.PanelOptions{
		Title:       locales.ConnectivitySelfCheck(),
		Description: locales.ConnectivitySelfCheckSubtitle(),
		Icon:        iui.GlyphIcon(icons.MaterialDns),
		Tone:        iui.TonePrimary,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			ui.Row().Style(s.Of(
				s.Direction(s.Horizontal), s.Width(s.Fill), s.Wrap(true),
				s.Align(s.Center), s.Gap(8),
			)).Children(func() {
				for _, target := range st.targets {
					iui.Chip(locales.ConnectivitySelfCheckCurrentServer(target.URL))
				}
			})
			ui.Dynamic(func() {
				running := st.selfRunning.Get()
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10),
				)).Children(func() {
					iui.ButtonPrimary(locales.ConnectivitySelfCheckRun(), iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: running,
						OnClick:  st.runSelfCheck,
					})
					if running {
						iui.ProgressRing(iui.ProgressRingOptions{
							Size:   16,
							Stroke: 2,
							Value:  func() float32 { return -1 },
							Label:  locales.ConnectivitySelfCheckRun(),
						})
					}
				})
			})
			ui.Dynamic(func() {
				results := st.selfResults.Get()
				if len(results) == 0 {
					iui.EmptyState(iui.EmptyStateOptions{
						Icon:  iui.GlyphIcon(icons.MaterialDns),
						Title: locales.ConnectivitySelfCheckEmptyTitle(),
						Body:  locales.ConnectivitySelfCheckEmptyHelper(),
					})
					return
				}
				for _, res := range results {
					connectivitySelfCheckCard(res)
				}
			})
		})
	})
}

// connectivitySelfCheckCard renders one target's averaged self-check result,
// mirroring Solian's _SelfCheckResultCard.
func connectivitySelfCheckCard(res connectivitySelfCheckResult) {
	ok := res.Successes > 0
	ink := iui.Error
	icon := iui.GlyphIcon(icons.MaterialError)
	if ok {
		ink = iui.Success
		icon = iui.FilledGlyphIcon(icons.MaterialCheckCircle)
	}
	avgText := "-"
	if ok {
		avgText = strconv.FormatInt(res.AvgLatency.Milliseconds(), 10)
	}
	lineStyle := s.Of(s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Dim), s.LineHeight(1.4))
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusChip), s.Background(iui.CardBg),
		s.Padding(12, 14), s.Gap(4),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		)).Children(func() {
			icon.Element(18).Style(s.Of(s.Width(18), s.Height(18), s.TextColor(ink), s.NoShrink(true)))
			ui.Text(res.Label).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(14), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
			))
		})
		ui.Text(locales.ConnectivitySelfCheckAvgDuration(avgText)).Style(lineStyle)
		ui.Text(locales.ConnectivitySelfCheckAttempts(res.Successes, res.Attempts, avgText)).Style(lineStyle)
		if res.LastStatus != 0 {
			ui.Text(locales.ConnectivitySelfCheckStatus(strconv.Itoa(res.LastStatus))).Style(lineStyle)
		}
		if res.Detail != "" {
			ui.Text(res.Detail).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12), s.TextColor(iui.Error), s.LineHeight(1.4),
			))
		}
	})
}

// speedTestPanel renders Solian's Cloudflare IP speed test: phase progress,
// start/stop controls, and the ranked results list.
func (st *connectivityPageState) speedTestPanel() {
	iui.ConsolePanel(iui.PanelOptions{
		Title:       locales.CfIpSpeedTest(),
		Description: locales.CfIpSpeedTestDesc(),
		Icon:        iui.GlyphIcon(icons.MaterialCloudSync),
		Tone:        iui.ToneInfo,
	}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				running := st.cfRunning.Get()
				phase := st.cfPhase.Get()
				label := locales.StartTest()
				if phase == connectivityPhaseComplete {
					label = locales.TestAgain()
				}
				ui.Row().Style(s.Of(
					s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(8),
				)).Children(func() {
					iui.ButtonPrimary(label, iui.ButtonOptions{
						Size:     iui.SizeSmall,
						Disabled: running,
						OnClick:  st.startCFScan,
					})
					if running {
						iui.Button(locales.Stop(), iui.ButtonOptions{
							Kind:    iui.KindOutline,
							Size:    iui.SizeSmall,
							OnClick: st.stopCFScan,
						})
					}
				})
			})
			ui.Dynamic(func() {
				st.speedTestProgress()
			})
			ui.Dynamic(func() {
				st.speedTestBody()
			})
		})
	})
}

// speedTestProgress draws the current scan phase, progress bar, and the IP
// under test. It renders nothing before a scan starts.
func (st *connectivityPageState) speedTestProgress() {
	phase := st.cfPhase.Get()
	running := st.cfRunning.Get()
	prog := st.cfProgress.Get()
	currentIP := st.cfCurrentIP.Get()
	if phase == connectivityPhaseIdle && !running && prog.Total == 0 {
		return
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center),
			s.Justify(s.SpaceBetween), s.Gap(8),
		)).Children(func() {
			ui.Text(connectivityPhaseLabel(phase)).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent),
			))
			if running && prog.Total > 0 {
				ui.Text(fmt.Sprintf("%d/%d %s", prog.Current, prog.Total, locales.IpsTested())).Style(s.Of(
					s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim),
				))
			}
		})
		if prog.Total > 0 || running {
			ui.ProgressBar(func() float64 {
				p := st.cfProgress.Get()
				if p.Total <= 0 {
					return 0
				}
				return float64(p.Current) / float64(p.Total)
			}).Style(s.Of(s.Width(s.Fill), s.TextColor(iui.Primary)))
		}
		if running && currentIP != "" {
			ui.Text(locales.TestingIp(currentIP)).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(11.5), s.TextColor(iui.Dim),
				s.SingleLine(true),
			))
		}
	})
}

// speedTestBody draws the error note, the ranked result rows, or the empty
// state inviting the user to start a scan.
func (st *connectivityPageState) speedTestBody() {
	errMsg := st.cfErr.Get()
	results := st.cfResults.Get()
	phase := st.cfPhase.Get()
	running := st.cfRunning.Get()
	switch {
	case errMsg != "":
		iui.Note(iui.ToneDanger, errMsg)
	case len(results) > 0:
		for i, res := range results {
			connectivityCFResultRow(i+1, res)
		}
	case running:
		// The progress block already shows the running stage.
	case phase == connectivityPhaseComplete:
		iui.Note(iui.ToneNeutral, locales.CfIpSpeedTestNoResults())
	default:
		ui.Column().Style(s.Of(
			s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center),
			s.Padding(18, 0), s.Gap(8),
		)).Children(func() {
			iui.GlyphIcon(icons.MaterialCloudSync).Element(32).Style(s.Of(
				s.Width(32), s.Height(32), s.TextColor(iui.Faint),
			))
			ui.Text(locales.CfIpSpeedTestDesc()).Style(s.Of(
				s.Font(iui.FontSans), s.FontSize(12.5), s.LineHeight(1.5),
				s.TextColor(iui.Dim), s.TextAlign(s.Center),
			))
		})
	}
}

// connectivityCFResultRow renders one ranked Cloudflare IP row, mirroring
// Solian's _ResultsView list tile: rank, IP, and its measured metrics.
func connectivityCFResultRow(rank int, res connectivityCFResult) {
	card := ui.Column().Style(s.Of(
		s.Width(s.Fill), s.Radius(iui.RadiusChip), s.Background(iui.CardBg),
		s.Padding(10, 12), s.Gap(4),
	))
	card.Children(func() {
		ui.Row().Style(s.Of(
			s.Direction(s.Horizontal), s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
		)).Children(func() {
			ui.Text("#" + strconv.Itoa(rank)).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(11), s.TextColor(iui.Faint), s.NoShrink(true),
			))
			ui.Text(res.IP).Style(s.Of(
				s.Font(iui.FontMono), s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(iui.BaseContent), s.Grow(1), s.SingleLine(true),
			))
			iui.FilledGlyphIcon(icons.MaterialCheckCircle).Element(16).Style(s.Of(
				s.Width(16), s.Height(16), s.TextColor(iui.Success), s.NoShrink(true),
			))
		})
		ui.Text(connectivityCFMetrics(res)).Style(s.Of(
			s.Font(iui.FontSans), s.FontSize(11.5), s.TextColor(iui.Dim), s.LineHeight(1.4),
		))
	})
}
