// Package proxy connects an application that has no network with those hosts that it may reach.
//
// It runs outside of the isolation, with the rights of the user, so all that it reads may be hostile.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jmeekerdev/calypso/internal/hosts"
)

const (
	// mostConnections is far above what programs need.
	mostConnections = 512
	headerTime      = 30 * time.Second
	idleTime        = 2 * time.Minute
	connectTime     = 30 * time.Second
)

// Proxy speaks HTTP. It sees only the names of hosts that are reached with encryption.
type Proxy struct {
	// Allowed are patterns of hosts from the configuration, which may also be in the local network.
	Allowed []string
	// Ask lets the user decide about any other host.
	Ask func(host string) (bool, error)
	// Addresses are those of the machine itself.
	Addresses func() ([]net.Addr, error)
}

// Serve answers at a listening socket until the returned function is called.
func (p Proxy) Serve(listening *os.File) (end func(), err error) {
	listener, err := net.FileListener(listening)
	if err != nil {
		return nil, err
	}
	silent := log.New(io.Discard, "", 0) // The user's terminal belongs to the application.
	forward := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			// The header could name another host than the one that was checked.
			r.Out.Host, r.Out.URL.RawQuery = r.Out.URL.Host, r.In.URL.RawQuery
		},
		Transport:     &http.Transport{DialContext: p.dial, DisableCompression: true, IdleConnTimeout: idleTime},
		FlushInterval: -1,
		ErrorLog:      silent,
		ErrorHandler:  func(w http.ResponseWriter, _ *http.Request, err error) { refuse(w, err) },
	}
	server := &http.Server{
		Handler:           http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.answer(w, r, forward) }),
		ReadHeaderTimeout: headerTime, IdleTimeout: idleTime, ErrorLog: silent,
	}
	go func() { _ = server.Serve(&limited{listener, make(chan struct{}, mostConnections)}) }()
	return func() { _ = server.Close() }, nil
}

func (p Proxy) answer(w http.ResponseWriter, r *http.Request, forward http.Handler) {
	host, err := target(r)
	if err != nil {
		http.Error(w, "calypso: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := p.decide(host); err != nil {
		refuse(w, fmt.Errorf("%s: %w", host, err))
		return
	}
	if r.Method != http.MethodConnect {
		forward.ServeHTTP(w, r)
		return
	}
	outside, err := p.dial(r.Context(), "tcp", host)
	if err != nil {
		refuse(w, err)
		return
	}
	defer func() { _ = outside.Close() }()
	tunnel(w, outside.(*net.TCPConn))
}

// target returns the host that a request is for.
func target(r *http.Request) (string, error) {
	switch {
	case r.Method == http.MethodConnect:
		return hosts.Canonical(r.Host)
	case r.URL.Scheme != "http" || r.URL.Host == "":
		return "", errors.New("this is a proxy, and no web server")
	case r.URL.Port() == "":
		return hosts.Canonical(strings.TrimSuffix(r.URL.Host, ":") + ":80")
	}
	return hosts.Canonical(r.URL.Host)
}

var errRefused = errors.New("this host is not allowed")

// decide looks up nothing before a host is allowed, because even its name could carry something out.
func (p Proxy) decide(host string) error {
	if hosts.Match(p.Allowed, host) {
		return nil
	}
	if ip, ok := hosts.IP(host); ok {
		if err := p.check(ip, false); err != nil {
			return err
		}
	}
	if name, _, _ := strings.Cut(host, ":"); name == "localhost" || strings.HasSuffix(name, ".localhost") {
		return errMachine
	}
	allowed, err := p.Ask(host)
	if err != nil {
		return fmt.Errorf("ask the user: %w", err)
	}
	if !allowed {
		return errRefused
	}
	return nil
}

func (p Proxy) check(ip netip.Addr, local bool) error {
	addresses, err := p.Addresses()
	if err != nil {
		return err
	}
	own, err := networksOf(addresses)
	if err != nil {
		return err
	}
	return checkAddress(ip, own, local)
}

// dial checks each address right before it is used, because a name can lead elsewhere the next time.
func (p Proxy) dial(ctx context.Context, network, host string) (net.Conn, error) {
	address, err := hosts.Address(host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: connectTime, Control: func(_, address string, _ syscall.RawConn) error {
		found, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		return p.check(found.Addr(), hosts.Match(p.Allowed, host))
	}}
	return dialer.DialContext(ctx, network, address)
}

// refuse tells the application why, which programs often show.
func refuse(w http.ResponseWriter, err error) {
	code := http.StatusBadGateway
	for _, forbidden := range []error{errRefused, errMachine, errLocal} {
		if errors.Is(err, forbidden) {
			code = http.StatusForbidden
		}
	}
	http.Error(w, "calypso: "+err.Error(), code)
}

// tunnel passes on what both sides say, until both have ended.
func tunnel(w http.ResponseWriter, outside *net.TCPConn) {
	connection, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = connection.Close() }()
	inside := connection.(*place)
	if err := inside.SetDeadline(time.Time{}); err != nil {
		return
	}
	if _, err := io.WriteString(inside, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	var directions sync.WaitGroup
	directions.Go(func() { pass(outside, buffered, inside.TCPConn) })
	pass(inside.TCPConn, outside, outside)
	directions.Wait()
}

// pass also passes on the end. If the other side is gone, nothing more is read for it.
func pass(to *net.TCPConn, from io.Reader, source *net.TCPConn) {
	_, _ = io.Copy(to, from)
	_, _ = to.CloseWrite(), source.CloseRead()
}
