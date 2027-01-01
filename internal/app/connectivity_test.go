package app

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"sync"
	"testing"
	"time"

	"solian/locales"

	"src.solsynth.dev/islandui/iuf/ui"
)

// connectivityStubProber stands in for the network prober so page and scan
// tests are deterministic and never touch the network.
type connectivityStubProber struct {
	mu sync.Mutex

	probeCalls    []string
	tcpCalls      []string
	httpCalls     []string
	downloadCalls []string
	downloadSizes []int64

	probeStatus  int
	probeLatency time.Duration
	probeErr     error

	tcpLatency time.Duration
	tcpOK      func(ip string) bool

	httpLatency time.Duration
	httpColo    string
	httpStatus  int
	httpOK      func(ip string) bool

	downloadMBps float64
	downloadOK   func(ip string) bool
}

func (p *connectivityStubProber) ProbeHTTP(ctx context.Context, endpoint string) (int, time.Duration, error) {
	p.mu.Lock()
	p.probeCalls = append(p.probeCalls, endpoint)
	p.mu.Unlock()
	if p.probeErr != nil {
		return 0, p.probeLatency, p.probeErr
	}
	return p.probeStatus, p.probeLatency, nil
}

func (p *connectivityStubProber) TCPPing(ctx context.Context, ip string, port int) (time.Duration, bool) {
	p.mu.Lock()
	p.tcpCalls = append(p.tcpCalls, ip)
	p.mu.Unlock()
	if p.tcpOK != nil && !p.tcpOK(ip) {
		return 0, false
	}
	return p.tcpLatency, true
}

func (p *connectivityStubProber) HTTPPing(ctx context.Context, ip, host string, port int, targetURL string) (time.Duration, string, int, bool) {
	p.mu.Lock()
	p.httpCalls = append(p.httpCalls, ip)
	p.mu.Unlock()
	if p.httpOK != nil && !p.httpOK(ip) {
		return 0, "", 0, false
	}
	status := p.httpStatus
	if status == 0 {
		status = http.StatusOK
	}
	return p.httpLatency, p.httpColo, status, true
}

func (p *connectivityStubProber) Download(ctx context.Context, ip, host string, port int, targetURL string, maxBytes int64) (float64, bool) {
	p.mu.Lock()
	p.downloadCalls = append(p.downloadCalls, ip)
	p.downloadSizes = append(p.downloadSizes, maxBytes)
	p.mu.Unlock()
	if p.downloadOK != nil && !p.downloadOK(ip) {
		return 0, false
	}
	return p.downloadMBps, true
}

func (p *connectivityStubProber) counts() (probes, tcp, httpPings, downloads int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.probeCalls), len(p.tcpCalls), len(p.httpCalls), len(p.downloadCalls)
}

func (p *connectivityStubProber) probeEndpoints() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.probeCalls...)
}

func (p *connectivityStubProber) downloadLimits() []int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]int64(nil), p.downloadSizes...)
}

func connectivityTestInRanges(addr netip.Addr, ranges []string) bool {
	for _, cidr := range ranges {
		prefix, err := netip.ParsePrefix(cidr)
		if err == nil && prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func TestConnectivityCFCandidatesSamplesCloudflareRanges(t *testing.T) {
	got := connectivityCFCandidates(connectivityCFIPv4Ranges, connectivityCFIPv6Ranges, 20)
	if len(got) != 20 {
		t.Fatalf("candidate count = %d, want 20", len(got))
	}
	seen := map[string]bool{}
	v4, v6 := 0, 0
	for _, ip := range got {
		if seen[ip] {
			t.Fatalf("duplicate candidate %q", ip)
		}
		seen[ip] = true
		addr, err := netip.ParseAddr(ip)
		if err != nil {
			t.Fatalf("candidate %q is not an IP: %v", ip, err)
		}
		if addr.Is4() {
			v4++
			if !connectivityTestInRanges(addr, connectivityCFIPv4Ranges) {
				t.Fatalf("IPv4 candidate %q is outside the Cloudflare ranges", ip)
			}
			continue
		}
		v6++
		if !connectivityTestInRanges(addr, connectivityCFIPv6Ranges) {
			t.Fatalf("IPv6 candidate %q is outside the Cloudflare ranges", ip)
		}
	}
	if v4 != 10 || v6 != 10 {
		t.Fatalf("candidate families = %d IPv4 / %d IPv6, want 10 / 10", v4, v6)
	}

	// Deterministic across calls.
	again := connectivityCFCandidates(connectivityCFIPv4Ranges, connectivityCFIPv6Ranges, 20)
	for i := range got {
		if got[i] != again[i] {
			t.Fatalf("candidates not deterministic at %d: %q vs %q", i, got[i], again[i])
		}
	}

	if got := connectivityCFCandidates(connectivityCFIPv4Ranges, connectivityCFIPv6Ranges, 0); got != nil {
		t.Fatalf("zero limit = %v, want nil", got)
	}
	v4Only := connectivityCFCandidates(connectivityCFIPv4Ranges, nil, 5)
	if len(v4Only) != 5 {
		t.Fatalf("IPv4-only candidates = %d, want 5", len(v4Only))
	}
	for _, ip := range v4Only {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !addr.Is4() || !connectivityTestInRanges(addr, connectivityCFIPv4Ranges) {
			t.Fatalf("IPv4-only candidate %q invalid", ip)
		}
	}
}

func TestConnectivityAggregateAttempts(t *testing.T) {
	timeout := errors.New("timeout")
	res := connectivityAggregateAttempts("Target api.example.test", []connectivityProbeSample{
		{StatusCode: 200, Latency: 30 * time.Millisecond},
		{Latency: time.Second, Err: timeout},
		{StatusCode: 200, Latency: 50 * time.Millisecond},
	})
	if res.Successes != 2 || res.Attempts != 3 {
		t.Fatalf("successes/attempts = %d/%d, want 2/3", res.Successes, res.Attempts)
	}
	if res.AvgLatency != 40*time.Millisecond {
		t.Fatalf("avg latency = %v, want 40ms", res.AvgLatency)
	}
	if res.LastStatus != 200 {
		t.Fatalf("last status = %d, want 200", res.LastStatus)
	}
	if res.Detail != "" {
		t.Fatalf("detail = %q, want empty when attempts succeeded", res.Detail)
	}

	failed := connectivityAggregateAttempts("Target down", []connectivityProbeSample{
		{Err: errors.New("connection refused")},
		{Err: timeout},
	})
	if failed.Successes != 0 || failed.AvgLatency != 0 {
		t.Fatalf("failed aggregate = %+v, want no successes and no latency", failed)
	}
	if failed.Detail != "timeout" {
		t.Fatalf("failed detail = %q, want last error", failed.Detail)
	}
}

func TestConnectivityExtractColo(t *testing.T) {
	cloudflare := http.Header{}
	cloudflare.Set("Server", "cloudflare")
	cloudflare.Set("Cf-Ray", "8f2a3b4c5d6e7f80-FRA")
	if got := connectivityExtractColo(cloudflare); got != "FRA" {
		t.Fatalf("cloudflare colo = %q, want FRA", got)
	}
	amz := http.Header{}
	amz.Set("X-Amz-Cf-Pop", "SFO5-C1")
	if got := connectivityExtractColo(amz); got != "SFO" {
		t.Fatalf("amz colo = %q, want SFO", got)
	}
	if got := connectivityExtractColo(http.Header{}); got != "" {
		t.Fatalf("empty header colo = %q, want empty", got)
	}
}

func TestConnectivityCFMetrics(t *testing.T) {
	res := connectivityCFResult{
		IP:           "104.16.1.1",
		TCPLatency:   12 * time.Millisecond,
		HTTPLatency:  25 * time.Millisecond,
		HTTPOK:       true,
		Colo:         "FRA",
		DownloadMBps: 1.5,
		DownloadOK:   true,
	}
	if got, want := connectivityCFMetrics(res), "12 ms TCP · 25 ms HTTP · FRA · 1.50 MB/s"; got != want {
		t.Fatalf("metrics = %q, want %q", got, want)
	}
	tcpOnly := connectivityCFResult{IP: "104.16.1.2", TCPLatency: 30 * time.Millisecond}
	if got, want := connectivityCFMetrics(tcpOnly), "30 ms TCP"; got != want {
		t.Fatalf("tcp-only metrics = %q, want %q", got, want)
	}
}

func TestConnectivityRunScanStagesBoundedAndSorted(t *testing.T) {
	candidates := connectivityCFCandidates(connectivityCFIPv4Ranges, connectivityCFIPv6Ranges, 12)
	if len(candidates) != 12 {
		t.Fatalf("candidates = %d, want 12", len(candidates))
	}
	stub := &connectivityStubProber{
		tcpLatency:   12 * time.Millisecond,
		httpLatency:  25 * time.Millisecond,
		httpColo:     "FRA",
		httpStatus:   http.StatusOK,
		downloadMBps: 1.5,
	}
	opts := connectivityScanOptions{
		Candidates:       candidates,
		Host:             "api.example.test",
		Port:             443,
		HTTPURL:          "https://api.example.test/",
		DownloadURL:      connectivityCFDownloadURL,
		TCPAttempts:      2,
		HTTPTargets:      4,
		DownloadTargets:  2,
		DownloadMaxBytes: 1 << 20,
		Concurrency:      3,
	}
	var phases []string
	var progressSnapshots int
	results, err := connectivityRunScan(context.Background(), stub, opts, func(ev connectivityScanEvent) {
		phases = append(phases, ev.Phase)
		if ev.Progress.Total > 0 && ev.Progress.Current > ev.Progress.Total {
			t.Errorf("progress %d/%d exceeds total", ev.Progress.Current, ev.Progress.Total)
		}
		if len(ev.Results) > 0 {
			progressSnapshots++
		}
	})
	if err != nil {
		t.Fatalf("run scan: %v", err)
	}
	probes, tcp, httpPings, downloads := stub.counts()
	if probes != 0 {
		t.Fatalf("scan made %d self-check probes, want 0", probes)
	}
	if tcp != len(candidates)*opts.TCPAttempts {
		t.Fatalf("TCP dials = %d, want %d", tcp, len(candidates)*opts.TCPAttempts)
	}
	if httpPings != opts.HTTPTargets {
		t.Fatalf("HTTP pings = %d, want %d", httpPings, opts.HTTPTargets)
	}
	if downloads != opts.DownloadTargets {
		t.Fatalf("downloads = %d, want %d", downloads, opts.DownloadTargets)
	}
	for _, limit := range stub.downloadLimits() {
		if limit != opts.DownloadMaxBytes {
			t.Fatalf("download max bytes = %d, want %d", limit, opts.DownloadMaxBytes)
		}
	}
	if len(results) != opts.DownloadTargets {
		t.Fatalf("results = %d, want %d download targets", len(results), opts.DownloadTargets)
	}
	for _, res := range results {
		if !res.HTTPOK || !res.DownloadOK || res.Colo != "FRA" {
			t.Fatalf("result missing expected probes: %+v", res)
		}
	}
	for i := 1; i < len(results); i++ {
		if results[i-1].DownloadMBps < results[i].DownloadMBps {
			t.Fatalf("results not sorted by download speed: %+v", results)
		}
	}
	if len(phases) == 0 || phases[0] != connectivityPhaseTCP {
		t.Fatalf("first phase = %v, want tcp", phases)
	}
	if phases[len(phases)-1] != connectivityPhaseComplete {
		t.Fatalf("last phase = %q, want complete", phases[len(phases)-1])
	}
	if progressSnapshots == 0 {
		t.Fatal("expected progress snapshots with results")
	}
}

func TestConnectivityRunScanFallsBackToTCPAndHandlesNoReachable(t *testing.T) {
	candidates := connectivityCFCandidates(connectivityCFIPv4Ranges, nil, 4)
	stub := &connectivityStubProber{
		tcpLatency: 15 * time.Millisecond,
		httpOK:     func(string) bool { return false },
	}
	opts := connectivityScanOptions{
		Candidates:       candidates,
		Host:             "api.example.test",
		Port:             443,
		HTTPURL:          "https://api.example.test/",
		DownloadURL:      connectivityCFDownloadURL,
		TCPAttempts:      1,
		HTTPTargets:      2,
		DownloadTargets:  1,
		DownloadMaxBytes: 1 << 20,
		Concurrency:      2,
	}
	results, err := connectivityRunScan(context.Background(), stub, opts, nil)
	if err != nil {
		t.Fatalf("run scan: %v", err)
	}
	if len(results) != len(candidates) {
		t.Fatalf("fallback results = %d, want %d TCP candidates", len(results), len(candidates))
	}
	_, _, httpPings, downloads := stub.counts()
	if httpPings != opts.HTTPTargets || downloads != 0 {
		t.Fatalf("HTTP pings/downloads = %d/%d, want %d/0", httpPings, downloads, opts.HTTPTargets)
	}
	for _, res := range results {
		if res.HTTPOK || res.DownloadOK {
			t.Fatalf("fallback result should be TCP-only: %+v", res)
		}
	}

	dead := &connectivityStubProber{
		tcpOK: func(string) bool { return false },
	}
	if _, err := connectivityRunScan(context.Background(), dead, opts, nil); !errors.Is(err, errConnectivityNoReachable) {
		t.Fatalf("unreachable scan error = %v, want errConnectivityNoReachable", err)
	}

	empty := opts
	empty.Candidates = nil
	if _, err := connectivityRunScan(context.Background(), stub, empty, nil); !errors.Is(err, errConnectivityNoReachable) {
		t.Fatalf("empty candidate scan error = %v, want errConnectivityNoReachable", err)
	}
}

func TestOpenConnectivityPushesRoute(t *testing.T) {
	app := NewApp(&fakeSource{}, "")
	app.openConnectivity()
	if got := app.nav.router.Path(); got != pathConnectivity {
		t.Fatalf("route = %q, want %q", got, pathConnectivity)
	}
}

func TestConnectivityPageRunsSelfCheckAndSpeedTest(t *testing.T) {
	app := NewApp(&fakeSource{}, "https://api.example.test")
	stub := &connectivityStubProber{
		probeStatus:  200,
		probeLatency: 40 * time.Millisecond,
		tcpLatency:   12 * time.Millisecond,
		httpLatency:  25 * time.Millisecond,
		httpColo:     "FRA",
		httpStatus:   http.StatusOK,
		downloadMBps: 1.5,
	}
	tt := ui.NewTesterWith(func() {
		app.connectivityPageWith(func() bool { return false }, stub)
	}, 1000, 1400, ui.TesterOptions{Now: testNow})
	defer tt.Close()

	if !tt.HasText(locales.ConnectivitySelfCheck()) || !tt.HasText(locales.CfIpSpeedTest()) {
		t.Fatalf("page missing section titles; texts = %q", tt.Texts())
	}

	if err := tt.Click(locales.ConnectivitySelfCheckRun()); err != nil {
		t.Fatalf("run self-check: %v", err)
	}
	pumpUntil(t, tt, "self-check result", func() bool {
		return tt.HasText(locales.ConnectivitySelfCheckAvgDuration("40")) &&
			tt.HasText(locales.ConnectivitySelfCheckAttempts(3, 3, "40"))
	})
	probes, _, _, _ := stub.counts()
	if probes != connectivitySelfCheckAttempts {
		t.Fatalf("self-check probes = %d, want %d", probes, connectivitySelfCheckAttempts)
	}
	endpoints := stub.probeEndpoints()
	if len(endpoints) != connectivitySelfCheckAttempts || endpoints[0] != "https://api.example.test/" {
		t.Fatalf("self-check endpoints = %v, want %q x%d", endpoints, "https://api.example.test/", connectivitySelfCheckAttempts)
	}
	if !tt.HasText(locales.ConnectivitySelfCheckTarget("api.example.test")) {
		t.Fatalf("self-check target label missing; texts = %q", tt.Texts())
	}
	if !tt.HasText(locales.ConnectivitySelfCheckStatus("200")) {
		t.Fatalf("self-check status missing; texts = %q", tt.Texts())
	}

	if err := tt.Click(locales.StartTest()); err != nil {
		t.Fatalf("start speed test: %v", err)
	}
	pumpUntil(t, tt, "speed test results", func() bool {
		return tt.HasText("1.50 MB/s")
	})

	// The fastest download targets are listed, ranked, with their metrics.
	pumpUntil(t, tt, "speed test row", func() bool {
		return tt.HasText("#1") && tt.HasText(connectivityCFMetrics(connectivityCFResult{
			TCPLatency:   12 * time.Millisecond,
			HTTPLatency:  25 * time.Millisecond,
			HTTPOK:       true,
			Colo:         "FRA",
			DownloadMBps: 1.5,
			DownloadOK:   true,
		}))
	})
	if _, _, httpPings, downloads := stub.counts(); httpPings != connectivityCFHTTPTargets || downloads != connectivityCFDownloadTargets {
		t.Fatalf("speed test HTTP pings/downloads = %d/%d, want %d/%d", httpPings, downloads, connectivityCFHTTPTargets, connectivityCFDownloadTargets)
	}
	if !tt.HasText(locales.TestAgain()) {
		t.Fatalf("completed scan should offer test again; texts = %q", tt.Texts())
	}
	if !tt.HasText("12 ms TCP") || !tt.HasText("FRA") {
		t.Fatalf("speed test row metrics missing; texts = %q", tt.Texts())
	}

	// Test again resets and completes another scan.
	if err := tt.Click(locales.TestAgain()); err != nil {
		t.Fatalf("test again: %v", err)
	}
	pumpUntil(t, tt, "second speed test", func() bool {
		_, _, _, downloads := stub.counts()
		return downloads == 2*connectivityCFDownloadTargets && tt.HasText(locales.TestAgain())
	})
}
