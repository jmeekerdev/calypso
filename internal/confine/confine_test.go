package confine

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	specVariable  = "TEST_SPEC"
	probeVariable = "TEST_PROBE"
)

// TestMain lets the test binary restrict itself and then start a second copy, which tries what it may do.
func TestMain(m *testing.M) {
	switch {
	case os.Getenv(probeVariable) != "":
		probe()
	case os.Getenv(specVariable) != "":
		runtime.LockOSThread()
		var s Spec
		err := json.Unmarshal([]byte(os.Getenv(specVariable)), &s)
		if err == nil {
			err = errors.Join(dropBounding(s.capabilities()), s.limit())
		}
		if err == nil {
			err = syscall.Exec("/proc/self/exe", []string{"probe"}, []string{probeVariable + "=1"})
		}
		fmt.Println("failed:", err)
		os.Exit(1)
	default:
		os.Exit(m.Run())
	}
}

func probe() {
	status, _ := os.ReadFile("/proc/self/status")
	for line := range strings.Lines(string(status)) {
		if name, value, _ := strings.Cut(strings.TrimSpace(line), ":\t"); strings.HasPrefix(name, "Cap") || name == "NoNewPrivs" {
			fmt.Printf("%s=%s\n", name, strings.TrimLeft(value, "0"))
		}
	}
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	report("listen", err)
	if err == nil {
		connection, err := net.Dial("tcp", tcp.Addr().String())
		report("connect", err)
		if err == nil {
			_ = connection.Close()
		}
	} else {
		_, err := net.DialTimeout("tcp", "127.0.0.1:1", time.Second)
		report("connect", err)
	}
	datagram, err := net.Dial("udp", "127.0.0.1:9")
	if err == nil {
		_, err = datagram.Write([]byte("x"))
	}
	report("send", err)
	_, err = net.ListenPacket("udp", "127.0.0.1:5353")
	report("receive", err)
	report("mount", syscall.Mount("tmpfs", "/tmp", "tmpfs", 0, ""))
	_, _, code := syscall.Syscall(syscall.SYS_PTRACE, 0, 0, 0)
	report("trace", code)
	report("signal", syscall.Kill(os.Getppid(), 0))
	command := exec.Command("/proc/self/exe")
	command.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}
	report("namespace", command.Start())
	report("parts", tryNamespaces(partNamespaces))
	report("mounts", tryNamespaces(syscall.CLONE_NEWUSER|syscall.CLONE_NEWNS))
	probeSockets()
	for name, call := range attacks {
		// Whatever the arguments, a call that the filter lets through gives another error.
		_, _, code := syscall.RawSyscall6(call, ^uintptr(0), ^uintptr(0), ^uintptr(0), ^uintptr(0), ^uintptr(0), ^uintptr(0))
		fmt.Printf("call %s=%v\n", name, code != syscall.ENOSYS)
	}
}

// tryNamespaces starts a program in new namespaces and an empty root, so at best the program is not found there.
func tryNamespaces(types uintptr) error {
	command := exec.Command("/proc/self/exe")
	command.SysProcAttr = &syscall.SysProcAttr{Cloneflags: types, Chroot: "/proc/self/fdinfo"}
	return command.Start()
}

// report tells only whether something was forbidden, because nothing listens at the addresses used.
func report(action string, err error) {
	forbidden := errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.ENOSYS)
	fmt.Printf("%s=%v\n", action, !forbidden)
}

// run applies a specification as root of a new user namespace, so that the test itself needs no rights.
func run(t *testing.T, s Spec) string {
	t.Helper()
	encoded, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("/proc/self/exe")
	command.Env = []string{specVariable + "=" + string(encoded)}
	command.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{HostID: os.Getgid(), Size: 1}},
	}
	output, err := command.CombinedOutput()
	if errors.Is(err, syscall.EPERM) {
		t.Skipf("this machine does not allow the test: %v %s", err, output)
	}
	if err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	return string(output)
}

func TestRestrictionsFollowPermissions(t *testing.T) {
	always := []string{"NoNewPrivs=1", "mount=false", "trace=false", "signal=false", "mounts=false"}
	for name, tc := range map[string]struct {
		spec Spec
		want []string
	}{
		"client":  {Spec{Client: true}, []string{"listen=false", "receive=false", "connect=true", "send=true", "CapBnd=\n", "CapEff=\n"}},
		"server":  {Spec{Server: true}, []string{"listen=true", "receive=true", "connect=false", "send=true", "CapEff=400\n", "CapAmb=400\n"}},
		"both":    {Spec{Client: true, Server: true}, []string{"listen=true", "receive=true", "connect=true", "send=true"}},
		"browser": {Spec{UID: 5, Client: true, Application: Application{IsolatesParts: true}}, []string{"listen=false", "connect=true", "CapEff=\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			output := run(t, tc.spec)
			own := fmt.Sprintf("namespace=%[1]v\nparts=%[1]v\n", tc.spec.IsolatesParts)
			for _, want := range append(append(tc.want, own), always...) {
				if !strings.Contains(output, want) {
					t.Errorf("no %q in:\n%s", want, output)
				}
			}
		})
	}
}

// TestDangerousCallsDoNotExist has a list of its own, so that a mistake in allowedCalls does not go unnoticed.
func TestDangerousCallsDoNotExist(t *testing.T) {
	for _, parts := range []bool{false, true} {
		output := run(t, Spec{Client: true, Server: true, Application: Application{IsolatesParts: parts}})
		for name := range attacks {
			allowed := parts && (name == "unshare" || name == "chroot")
			if want := fmt.Sprintf("call %s=%v\n", name, allowed); !strings.Contains(output, want) {
				t.Errorf("isolates parts %v: no %q", parts, want)
			}
		}
	}
}

func TestCallsAreListedOnce(t *testing.T) {
	calls := Spec{Application: Application{IsolatesParts: true}}.calls()
	slices.Sort(calls)
	if unique := slices.Compact(slices.Clone(calls)); len(unique) != len(calls) {
		t.Errorf("%d of %d calls are listed twice", len(calls)-len(unique), len(calls))
	}
}

func TestOnlyServersWithoutRootGetOneCapability(t *testing.T) {
	for want, s := range map[uint64]Spec{0: {UID: 5}, 1 << capNetBindService: {UID: 5, Server: true}} {
		if got := s.capabilities(); got != want {
			t.Errorf("%+v has capabilities %x, want %x", s, got, want)
		}
	}
}

func TestProgramsWithoutNetworkGetTheirOwn(t *testing.T) {
	if (Spec{}).Namespaces()&syscall.CLONE_NEWNET == 0 {
		t.Error("a program without network permissions shares the network")
	}
	if (Spec{Client: true}).Namespaces()&syscall.CLONE_NEWNET != 0 {
		t.Error("a client has no access to the network")
	}
}

func TestPartsGetFewCapabilities(t *testing.T) {
	const own = 1<<capSysAdmin | 1<<capSysChroot
	for _, tc := range []struct {
		spec Spec
		want uint64
	}{
		{Spec{UID: 5, Client: true, Application: Application{IsolatesParts: true}}, own},
		{Spec{UID: 5, Server: true, Application: Application{IsolatesParts: true}}, own | 1<<capNetBindService},
	} {
		set, rules := tc.spec.rules()
		if set.permissions != permissionNamespaces|permissionCapabilities {
			t.Errorf("%+v handles %b", tc.spec, set.permissions)
		}
		if !slices.Contains(rules, rule{ruleCapability, [3]uint64{permissionCapabilities, tc.want}}) {
			t.Errorf("%+v allows %+v, want the capabilities %x", tc.spec, rules, tc.want)
		}
	}
}

func TestNothingRunsAsRoot(t *testing.T) {
	for _, s := range []Spec{{}, {UID: 5}, {GID: 5}} {
		if err := s.check(); err == nil {
			t.Errorf("%+v is accepted", s)
		}
	}
	if err := (Spec{UID: 5, GID: 5}).check(); err != nil {
		t.Error(err)
	}
}
