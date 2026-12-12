package cli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sort"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/qr"
	"github.com/kmk2t/atask/internal/web"
)

const DefaultWebPort = 7362

func cmdWeb(c *ctx, args []string) error {
	fs := c.flags("web")
	port := fs.Int("port", DefaultWebPort, "port on 127.0.0.1 (0 picks a free one)")
	noOpen := fs.Bool("no-open", false, "do not open the browser; only print the address")
	interval := fs.Duration("interval", 2*time.Second, "how often the page looks for changes in the database")
	lan := fs.Bool("lan", false, "also listen on this machine's address on the local network, for phones; prints a URL with a password of this run in it, and its QR code")
	lanIP := fs.String("lan-ip", "", "the address --lan listens on, when the one it picks is not the right one (implies --lan)")
	pos, err := c.parse(fs, args)
	if err != nil {
		return err
	}
	switch {
	case len(pos) != 0:
		return usage("web", "web takes no positional arguments")
	case *port < 0 || *port > 65535:
		return usage("web", "--port takes 0 to 65535")
	case *interval < 100*time.Millisecond:
		return usage("web", "--interval must be at least 100ms")
	}
	var lanAddr net.IP
	if *lan || *lanIP != "" {
		if lanAddr, err = c.chooseLANAddr(*lanIP); err != nil {
			return err
		}
	}
	if err := c.open(); err != nil {
		return err
	}
	// The page writes, and a screenshot of it would show the real items.
	if c.shadow != nil {
		return c.shadow
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)))
	if err != nil {
		return errs.New(errs.Usage, fmt.Sprintf("is atask web already running? open http://127.0.0.1:%d/, or pass --port 0 to use a free port", *port),
			"cannot listen on 127.0.0.1:%d: %s", *port, err)
	}
	defer ln.Close()
	p := ln.Addr().(*net.TCPAddr).Port
	token, err := newToken()
	if err != nil {
		return err
	}
	opt := web.Options{
		Store: c.st,
		Actor: c.actor(),
		Hosts: []string{fmt.Sprintf("127.0.0.1:%d", p), fmt.Sprintf("localhost:%d", p)},
		Token: token, Interval: *interval,
	}
	var lanLn net.Listener
	var lanURL string
	if lanAddr != nil {
		hostPort := net.JoinHostPort(lanAddr.String(), strconv.Itoa(p))
		if lanLn, err = net.Listen("tcp", hostPort); err != nil {
			return errs.New(errs.Usage, "pick another address with --lan-ip, or another port with --port",
				"cannot listen on %s: %s", hostPort, err)
		}
		defer lanLn.Close()
		lanToken, err := newLANToken()
		if err != nil {
			return err
		}
		opt.LANHosts, opt.LANToken = []string{hostPort}, lanToken
		lanURL = "http://" + hostPort + "/?t=" + lanToken
	}
	base := c.app.Ctx
	if base == nil {
		base = context.Background()
	}
	run, stop := signal.NotifyContext(base, os.Interrupt, syscall.SIGTERM)
	defer stop()
	var backupMu sync.Mutex
	opt.Items = func() *item.Service {
		svc := c.items()
		svc.BeforeWrite = func(now time.Time) {
			backupMu.Lock()
			defer backupMu.Unlock()
			c.dailyBackup(now)
		}
		return svc
	}
	srv, err := web.New(run, opt)
	if err != nil {
		return err
	}
	defer srv.Close()
	url := fmt.Sprintf("http://127.0.0.1:%d/", p)
	fmt.Fprintf(c.stdout, "atask web: %s (acting as %q; Ctrl-C stops it)\n", url, c.actor())
	if lanLn != nil {
		printLAN(c, lanURL)
	}
	if !*noOpen {
		open := c.app.OpenBrowser
		if open == nil {
			open = openBrowser
		}
		if err := open(url); err != nil {
			fmt.Fprintf(c.stderr, "atask: warning: could not open the browser (%s); open %s yourself\n", err, url)
		}
	}

	servers := []*http.Server{{Handler: srv, ReadHeaderTimeout: 10 * time.Second}}
	listeners := []net.Listener{ln}
	if lanLn != nil {
		servers = append(servers, &http.Server{Handler: srv.LAN(), ReadHeaderTimeout: 10 * time.Second})
		listeners = append(listeners, lanLn)
	}
	served := make(chan error, len(servers))
	for i, hs := range servers {
		go func() { served <- hs.Serve(listeners[i]) }()
	}
	var failed error
	select {
	case failed = <-served:
	case <-run.Done():
	}
	// net/http's Shutdown waits up to 5s for a connection that never sent a
	// request (browsers open spare ones); after 1s those are closed instead.
	shut, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, hs := range servers {
		if err := hs.Shutdown(shut); errors.Is(err, context.DeadlineExceeded) {
			hs.Close()
		} else if err != nil && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		return failed
	}
	for range servers {
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	return nil
}

func printLAN(c *ctx, url string) {
	fmt.Fprintf(c.stdout, "atask web: on the network: %s (open it on a phone on the same Wi-Fi, or scan the code)\n", url)
	if code, err := qr.Encode([]byte(url)); err == nil {
		fmt.Fprint(c.stdout, code.Terminal(2))
	}
	fmt.Fprintln(c.stderr, "atask: warning: anyone on the same Wi-Fi who knows this URL can read and change the items (as this role)")
}

func (c *ctx) chooseLANAddr(want string) (net.IP, error) {
	if want != "" {
		ip := net.ParseIP(want)
		if ip == nil {
			return nil, usage("web", fmt.Sprintf("--lan-ip %q is not an IP address", want))
		}
		if ip.IsLoopback() || ip.IsUnspecified() || ip.IsMulticast() {
			return nil, usage("web", fmt.Sprintf("--lan-ip %s is not an address on the network (0.0.0.0 and loopback are not taken)", want))
		}
		return ip, nil
	}
	addrs := c.app.LANAddrs
	if addrs == nil {
		addrs = lanCandidates
	}
	found, err := addrs()
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, errs.New(errs.Usage, "connect to a Wi-Fi or a wired network, or give the address with --lan-ip",
			"found no address on the local network")
	}
	if len(found) > 1 {
		var rest []string
		for _, ip := range found[1:] {
			rest = append(rest, ip.String())
		}
		fmt.Fprintf(c.stderr, "atask: using %s; this machine also has %v (pick one with --lan-ip)\n", found[0], rest)
	}
	return found[0], nil
}

func lanCandidates() ([]net.IP, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []net.IP
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 || ifc.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := n.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			out = append(out, ip)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].IsPrivate() && !out[j].IsPrivate() })
	return out, nil
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func newLANToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func openBrowser(url string) error {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	cmd := exec.Command(name, url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
