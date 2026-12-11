package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestWebUsage(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	for _, args := range [][]string{
		{"web", "extra"},
		{"web", "--port", "-1"},
		{"web", "--port", "70000"},
		{"web", "--interval", "10ms"},
		{"web", "--nope"},
		{"web", "--lan-ip", "nope"},
		{"web", "--lan-ip", "127.0.0.1"},
		{"web", "--lan-ip", "0.0.0.0"},
		{"web", "--lan-ip", "::"},
	} {
		h.fails(1, nil, args...)
	}

	app := h.app()
	app.LANAddrs = func() ([]net.IP, error) { return nil, nil }
	var out, errb bytes.Buffer
	if code := app.Run([]string{"web", "--lan", "--no-open"}, map[string]string{"HOME": h.home}, strings.NewReader(""), &out, &errb); code != 1 ||
		!strings.Contains(errb.String(), "no address on the local network") || !strings.Contains(errb.String(), "--lan-ip") {
		t.Fatalf("exit %d: %q", code, errb.String())
	}
}

func TestLANCandidates(t *testing.T) {
	ips, err := lanCandidates()
	if err != nil {
		t.Fatal(err)
	}
	seenPublic := false
	for _, ip := range ips {
		if ip.To4() == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			t.Errorf("candidate %s", ip)
		}
		if !ip.IsPrivate() {
			seenPublic = true
		} else if seenPublic {
			t.Errorf("private %s after a public address: %v", ip, ips)
		}
	}
}

func TestWebLAN(t *testing.T) {
	if l, err := net.Listen("tcp", "[::1]:0"); err != nil {
		t.Skipf("no ::1 here: %v", err)
	} else {
		l.Close()
	}
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "seen from the phone", "-a", "lead")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := h.app()
	app.Ctx = ctx
	app.LANAddrs = func() ([]net.IP, error) { return []net.IP{net.IPv6loopback, net.ParseIP("192.0.2.9")}, nil }
	var out, errb syncBuffer
	code := make(chan int, 1)
	go func() {
		code <- app.Run([]string{"web", "--port", "0", "--no-open", "--lan"}, map[string]string{"HOME": h.home, "ATASK_ROLE": "lead"},
			strings.NewReader(""), &out, &errb)
	}()
	re := regexp.MustCompile(`on the network: (http://\[::1\]:(\d+)/)\?t=([A-Za-z0-9_-]{22}) `)
	var m []string
	for deadline := time.Now().Add(5 * time.Second); m == nil && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		m = re.FindStringSubmatch(out.String())
	}
	if m == nil {
		t.Fatalf("no LAN address printed: %q %q", out.String(), errb.String())
	}
	lanBase, port, lanToken := m[1], m[2], m[3]
	local := "http://127.0.0.1:" + port + "/"
	if !strings.Contains(out.String(), local) || !strings.Contains(out.String(), "\x1b[30;107m") {
		t.Errorf("stdout %q", out.String())
	}
	for _, want := range []string{"using ::1", "192.0.2.9", "who knows this URL can read and change"} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("stderr lacks %q: %q", want, errb.String())
		}
	}

	get := func(client *http.Client, url string) (int, string) {
		t.Helper()
		res, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	for _, u := range []string{lanBase, lanBase + "api/items", lanBase + "?t=wrong", lanBase + "static/app.js"} {
		if c, body := get(http.DefaultClient, u); c != http.StatusNotFound || body != "" {
			t.Errorf("%s: %d %q", u, c, body)
		}
	}

	jar, _ := cookiejar.New(nil)
	phone := &http.Client{Jar: jar}
	c, page := get(phone, lanBase+"?t="+lanToken)
	tok := regexp.MustCompile(`name="atask-token" content="([0-9a-f]{64})"`).FindStringSubmatch(page)
	if c != http.StatusOK || tok == nil {
		t.Fatalf("LAN page: %d\n%s", c, page)
	}
	if c, body := get(phone, lanBase+"api/items"); c != http.StatusOK || !strings.Contains(body, "seen from the phone") {
		t.Fatalf("LAN list: %d %s", c, body)
	}
	if c, _ := get(phone, lanBase+"api/items/1"); c != http.StatusOK {
		t.Fatalf("LAN item: %d", c)
	}

	post := func(client *http.Client, origin string) int {
		t.Helper()
		req, _ := http.NewRequest("POST", lanBase+"api/items/1/comment", strings.NewReader(`{"body":"from the phone"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Atask-Token", tok[1])
		req.Header.Set("Origin", origin)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := post(http.DefaultClient, strings.TrimSuffix(lanBase, "/")); c != http.StatusNotFound {
		t.Errorf("write without the LAN cookie: %d", c)
	}
	for _, origin := range []string{"http://evil.example", "http://127.0.0.1:" + port, "http://192.0.2.9:" + port} {
		if c := post(phone, origin); c != http.StatusForbidden {
			t.Errorf("write from %s: %d", origin, c)
		}
	}
	if c := post(phone, strings.TrimSuffix(lanBase, "/")); c != http.StatusOK {
		t.Fatalf("LAN write: %d", c)
	}

	cancel()
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit %d: %s", c, errb.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("atask web did not stop")
	}
	var shown struct {
		Comments []struct{ Body string } `json:"comments"`
	}
	if err := json.Unmarshal([]byte(h.mustRun("show", "1", "--format", "json")), &shown); err != nil {
		t.Fatal(err)
	}
	if len(shown.Comments) != 1 || shown.Comments[0].Body != "from the phone" {
		t.Fatalf("%+v", shown)
	}
}

func TestWeb(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	h.mustRun("add", "from the command line", "-a", "lead")
	opened := ""
	ctx, cancel := context.WithCancel(context.Background())
	app := h.app()
	app.Ctx = ctx
	app.OpenBrowser = func(url string) error { opened = url; return nil }
	var out, errb syncBuffer
	code := make(chan int, 1)
	go func() {
		code <- app.Run([]string{"web", "--port", "0"}, map[string]string{"HOME": h.home, "ATASK_ROLE": "lead"},
			strings.NewReader(""), &out, &errb)
	}()

	re := regexp.MustCompile(`http://127\.0\.0\.1:\d+/`)
	var base string
	for deadline := time.Now().Add(5 * time.Second); base == "" && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		base = re.FindString(out.String())
	}
	if base == "" {
		cancel()
		t.Fatalf("no address printed: %q %q", out.String(), errb.String())
	}
	if !strings.Contains(out.String(), `acting as "lead"`) {
		t.Errorf("stdout %q", out.String())
	}

	res, err := http.Get(base)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(res.Body)
	res.Body.Close()
	token := regexp.MustCompile(`name="atask-token" content="([0-9a-f]{64})"`).FindSubmatch(page)
	if token == nil {
		t.Fatalf("no token in the page:\n%s", page)
	}

	post := func(path, body string, tok string) int {
		req, _ := http.NewRequest("POST", base+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Atask-Token", tok)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if c := post("api/items/1/done", `{"note":"from the browser"}`, "wrong"); c != http.StatusForbidden {
		t.Fatalf("wrong token: %d", c)
	}
	if c := post("api/items/1/done", `{"note":"from the browser"}`, string(token[1])); c != http.StatusOK {
		t.Fatalf("done: %d", c)
	}

	cancel()
	select {
	case c := <-code:
		if c != 0 {
			t.Fatalf("exit %d: %s", c, errb.String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("atask web did not stop")
	}
	if opened != base {
		t.Errorf("opened %q, want %q", opened, base)
	}

	var shown struct {
		Status   string `json:"status"`
		Comments []struct {
			Author, Body string
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(h.mustRun("show", "1", "--format", "json")), &shown); err != nil {
		t.Fatal(err)
	}
	if shown.Status != "done" || len(shown.Comments) != 1 || shown.Comments[0].Author != "lead" || shown.Comments[0].Body != "from the browser" {
		t.Fatalf("%+v", shown)
	}
}

func TestWebPortInUse(t *testing.T) {
	h := newHarness(t)
	h.mustRun("init")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := h.app()
	app.Ctx = ctx
	var out, errb syncBuffer
	done := make(chan int, 1)
	go func() {
		done <- app.Run([]string{"web", "--port", "0", "--no-open"}, map[string]string{"HOME": h.home}, strings.NewReader(""), &out, &errb)
	}()
	re := regexp.MustCompile(`127\.0\.0\.1:(\d+)/`)
	var port string
	for deadline := time.Now().Add(5 * time.Second); port == "" && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if m := re.FindStringSubmatch(out.String()); m != nil {
			port = m[1]
		}
	}
	if port == "" {
		t.Fatalf("no address printed: %q", errb.String())
	}
	errOut := h.fails(1, nil, "web", "--port", port, "--no-open")
	if !strings.Contains(errOut, "already running") {
		t.Errorf("stderr %q", errOut)
	}
	cancel()
	if c := <-done; c != 0 {
		t.Fatalf("exit %d: %s", c, errb.String())
	}
}
