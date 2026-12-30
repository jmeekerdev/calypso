package proxy

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAddressesOfTheMachineAndItsNetworks(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("203.0.113.5/24"), netip.MustParsePrefix("2001:db8:1::5/64")}
	for address, want := range map[string]error{
		"198.51.100.1": nil, "2001:db8:2::1": nil, "64:ff9b::198.51.100.1": nil, "1.1.1.1": nil,
		"127.0.0.1": errMachine, "127.9.9.9": errMachine, "::1": errMachine, "0.0.0.0": errMachine, "0.1.2.3": errMachine, "::": errMachine, "::ffff:127.0.0.1": errMachine,
		"203.0.113.5": errMachine, "2001:db8:1::5": errMachine, "224.0.0.251": errMachine, "ff02::1": errMachine, "255.255.255.255": errMachine, "64:ff9b::127.0.0.1": errMachine,
		"203.0.113.6": errLocal, "2001:db8:1::6": errLocal, "10.0.0.1": errLocal, "172.16.0.1": errLocal, "192.168.1.1": errLocal, "169.254.169.254": errLocal, "100.100.0.1": errLocal,
		"fd00::1": errLocal, "fe80::1%eth0": errLocal, "::ffff:192.168.1.1": errLocal, "64:ff9b::192.168.1.1": errLocal, "240.0.0.1": errLocal,
	} {
		ip := netip.MustParseAddr(address)
		if got := checkAddress(ip, own, false); !errors.Is(got, want) || want == nil && got != nil {
			t.Errorf("%s: got %v", address, got)
		}
		if got := checkAddress(ip, own, true); (got != nil) != (want == errMachine) {
			t.Errorf("%s from the configuration: got %v", address, got)
		}
	}
}

// world is an application's view of the proxy, and what it asks the user.
type world struct {
	mutex  sync.Mutex
	asked  []string
	answer func(host string) (bool, error)
	proxy  string
}

func (w *world) ask(host string) (bool, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.asked = append(w.asked, host)
	return w.answer(host)
}

func newWorld(t *testing.T, allowed ...string) *world {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	file, err := listener.(*net.TCPListener).File()
	if err != nil {
		t.Fatal(err)
	}
	w := &world{proxy: listener.Addr().String(), answer: func(string) (bool, error) { return false, nil }}
	end, err := Proxy{Allowed: allowed, Ask: w.ask, Addresses: func() ([]net.Addr, error) { return nil, nil }}.Serve(file)
	if err := errors.Join(err, file.Close(), listener.Close()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(end)
	return w
}

// say sends a request as it is, and returns the code and text of the answer.
func (w *world) say(t *testing.T, request string) (int, string) {
	t.Helper()
	connection, err := net.Dial("tcp", w.proxy)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	_, err = io.WriteString(connection, request)
	if err := errors.Join(err, connection.SetDeadline(time.Now().Add(10*time.Second))); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode == http.StatusOK && strings.HasPrefix(request, "CONNECT") {
		return response.StatusCode, ""
	}
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

func connect(host string) string {
	return "CONNECT " + host + " HTTP/1.1\r\nHost: " + host + "\r\n\r\n"
}

func get(host string) string {
	return "GET http://" + host + "/ HTTP/1.1\r\nHost: " + host + "\r\nConnection: close\r\n\r\n"
}

func TestUnknownHostsAreAskedAbout(t *testing.T) {
	w := newWorld(t, "listed.invalid", "*.below.invalid")
	for request, want := range map[string]string{
		connect("Asked.invalid:443"): "asked.invalid", connect("asked.invalid:22"): "asked.invalid:22", get("asked.invalid"): "asked.invalid:80", get("asked.invalid:8080"): "asked.invalid:8080",
		get("listed.invalid"): "listed.invalid:80", connect("below.invalid:443"): "below.invalid", connect("198.51.100.1:443"): "198.51.100.1",
	} {
		w.asked = nil
		code, text := w.say(t, request)
		if len(w.asked) != 1 || w.asked[0] != want || code != http.StatusForbidden || !strings.Contains(text, errRefused.Error()) {
			t.Errorf("%q: asked %q, got %d %q", request, w.asked, code, text)
		}
	}
	// These are refused or tried without a question.
	for request, want := range map[string]int{
		connect("127.0.0.1:443"): http.StatusForbidden, connect("[::1]:443"): http.StatusForbidden, connect("192.168.1.1:443"): http.StatusForbidden,
		connect("localhost:443"): http.StatusForbidden, get("localhost:3000"): http.StatusForbidden, get("a.localhost"): http.StatusForbidden,
		connect("listed.invalid:443"): http.StatusBadGateway, connect("a.below.invalid:443"): http.StatusBadGateway,
		"GET / HTTP/1.1\r\nHost: listed.invalid\r\n\r\n": http.StatusBadRequest, "GET https://asked.invalid/ HTTP/1.1\r\nHost: a\r\n\r\n": http.StatusBadRequest,
		connect("a_b*:443"): http.StatusBadRequest,
	} {
		w.asked = nil
		if code, text := w.say(t, request); code != want || len(w.asked) != 0 {
			t.Errorf("%q: asked %q, got %d %q", request, w.asked, code, text)
		}
	}
}

func TestProblemsWithTheQuestionRefuse(t *testing.T) {
	w := newWorld(t)
	w.answer = func(string) (bool, error) { return true, errors.New("no desktop") }
	if code, text := w.say(t, connect("asked.invalid:443")); code != http.StatusBadGateway || !strings.Contains(text, "no desktop") {
		t.Errorf("got %d %q", code, text)
	}
}

// Nobody is asked where a name leads. An allowed one must still not lead to servers of the user.
func TestAllowedNamesDoNotLeadToTheMachine(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the server was reached") }))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	for _, host := range []string{"localhost:" + port, "127.0.0.1:" + port} {
		w := newWorld(t, host)
		for _, request := range []string{connect(host), get(host)} {
			if code, text := w.say(t, request); code != http.StatusForbidden || !strings.Contains(text, errMachine.Error()) {
				t.Errorf("%q: got %d %q", request, code, text)
			}
		}
	}
}

// reachable is an address of this machine that the proxy takes for that of another one.
func reachable(t *testing.T) string {
	t.Helper()
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range addresses {
		if ip := address.(*net.IPNet).IP; ip.To4() != nil && !ip.IsLoopback() {
			return ip.String()
		}
	}
	t.Skip("this machine has no network")
	return ""
}

func TestAllowedHostsAreReached(t *testing.T) {
	listener, err := net.Listen("tcp", net.JoinHostPort(reachable(t), "0"))
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%s %s %q", r.Host, r.URL, r.Header["Proxy-Authorization"])
	})
	for _, encrypted := range []bool{false, true} {
		server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
		if encrypted {
			if server.Listener, err = net.Listen("tcp", address); err != nil {
				t.Fatal(err)
			}
			server.StartTLS()
		} else {
			server.Start()
		}
		w := newWorld(t, address)
		client := server.Client()
		if encrypted {
			client.Transport.(*http.Transport).TLSClientConfig.ServerName = "example.com" // The certificate is for that.
		}
		client.Transport.(*http.Transport).Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: w.proxy, User: url.UserPassword("a", "b")})
		response, err := client.Get(server.URL + "/a?b;c")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		if want := address + " /a?b;c []"; err != nil || string(body) != want {
			t.Errorf("encrypted %v: got %q, %v", encrypted, body, err)
		}
		_ = response.Body.Close()
		if !encrypted {
			if _, text := w.say(t, "GET http://"+address+"/ HTTP/1.1\r\nHost: other.invalid\r\nConnection: close\r\n\r\n"); !strings.HasPrefix(text, address) {
				t.Errorf("the server was told %q", text)
			}
		}
		client.CloseIdleConnections()
		server.Close()
	}
}

func TestConnectionsMakeRoomForOthers(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	l := &limited{listener, make(chan struct{}, 1)}
	for range 3 {
		client, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		connection, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		_, _, _ = connection.Close(), connection.Close(), client.Close()
	}
	if len(l.places) != 0 {
		t.Error("a place is still taken")
	}
}
