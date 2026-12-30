package applications

import (
	"fmt"
	"path/filepath"

	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// Names in /etc. The module for NixOS has to know those that lead on into the store.
var (
	// Without them, there are no fonts, no local time and no libraries outside of the usual places.
	basicSettings = []string{"fonts", "ld.so.cache", "localtime", "zoneinfo"}
	// They say how names of other machines and services are found.
	networkSettings = []string{"gai.conf", "host.conf", "hosts", "nsswitch.conf", "protocols", "resolv.conf", "services"}
	// They say whom to trust. OpenSSL reads the last one on Arch.
	certificates = []string{"ssl/certs", "ssl/trust-source", "ssl/cert.pem"}
	// They lead programs that know only ALSA to PipeWire.
	soundSettings = []string{"alsa", "asound.conf"}
	// The server for PulseAudio is a part of PipeWire.
	soundServerSettings = []string{"pipewire"}
)

func networked(p policy.Application) bool {
	return p.Allows(policy.NetworkClient) || p.Allows(policy.NetworkServer)
}

func hasSound(p policy.Application) bool {
	return p.Allows(policy.AudioPlayback) || p.Allows(policy.Microphone)
}

// settings are those of the machine that the application needs for what it may do.
func settings(p policy.Application) []string {
	list := append([]string{}, basicSettings...)
	if networked(p) {
		list = append(list, networkSettings...)
	}
	if networked(p) || p.Allows(policy.NetworkHosts) {
		list = append(list, certificates...)
	}
	if hasSound(p) {
		list = append(list, soundSettings...)
	}
	return list
}

// ownFiles name the application's own account, which no other list has, and neither other users nor the machine.
func ownFiles(p policy.Application, id uint32) map[string]string {
	files := map[string]string{
		"/etc/passwd":     fmt.Sprintf("root:x:0:0::/root:/nonexistent\nuser:x:%d:%d::%s:/bin/sh\n", id, id, layout.ApplicationHome),
		"/etc/group":      fmt.Sprintf("root:x:0:\nuser:x:%d:\n", id),
		"/etc/machine-id": fmt.Sprintf("%032x\n", id),
	}
	if !networked(p) {
		files["/etc/hosts"] = "127.0.0.1 localhost\n::1 localhost\n"
		files["/etc/nsswitch.conf"] = "hosts: files\n"
	}
	return files
}

// systemEnvironment tells where programs, icons and languages are.
func systemEnvironment(p policy.Application, shared string, shell map[string]string) []string {
	path, own := "PATH="+programPath(p, shell), filepath.Join(p.Root(), "share")
	if shared == "" {
		return []string{path, "XDG_DATA_DIRS=" + searchPath(own, shell["XDG_DATA_DIRS"], layout.DataPath)}
	}
	common := filepath.Join(shared, "share")
	return []string{
		path, "XDG_DATA_DIRS=" + searchPath(own, shell["XDG_DATA_DIRS"], common),
		"XCURSOR_PATH=" + filepath.Join(common, "icons"), "LOCALE_ARCHIVE=" + filepath.Join(shared, "lib/locale/locale-archive"),
	}
}
