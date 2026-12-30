// Package firewall keeps isolated applications away from servers on the same machine.
//
// The rules are in a table of nftables that belongs to the daemon, so nobody else can change it, not even by removing all rules.
package firewall

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"sync"
	"syscall"
)

const (
	tableName = "calypso"
	chainName = "output"
	setName   = "ports"

	nameServerPort = 53
)

// Firewall belongs to whoever holds it open.
type Firewall struct {
	kernel  *connection
	mutex   sync.Mutex // Protects allowed.
	allowed map[uint32][]uint16
}

// Protect refuses connections of the accounts from first to last to servers on this machine, at any of its addresses.
//
// Name servers are the exception. If the daemon crashes, the rules stay until the next one replaces them.
func Protect(first, last uint32) (*Firewall, error) {
	kernel, err := dial()
	if err != nil {
		return nil, fmt.Errorf("open the firewall: %w", err)
	}
	f := &Firewall{kernel: kernel, allowed: map[uint32][]uint16{}}
	if err := kernel.send(table(first, last)...); err != nil {
		_ = kernel.close()
		return nil, fmt.Errorf("add rules to the firewall: %w", err)
	}
	return f, nil
}

// RemoveUnused removes the rules that a daemon has left. Those of a running one stay.
func RemoveUnused() error {
	kernel, err := dial()
	if err != nil {
		return fmt.Errorf("open the firewall: %w", err)
	}
	err = kernel.send(message{kind: deleteTable, attributes: text(1, tableName)})
	// The kernel does not let anyone but the daemon remove the rules while it runs.
	if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.EPERM) {
		err = nil
	}
	return errors.Join(err, kernel.close())
}

// Allow lets an account reach servers on these TCP ports of the machine, and on no others.
func (f *Firewall) Allow(id uint32, ports []uint16) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	ports = slices.Compact(slices.Sorted(slices.Values(ports)))
	var changes []message
	if old := f.allowed[id]; len(old) > 0 {
		changes = append(changes, message{kind: deleteElements, attributes: elements(id, old)})
	}
	if len(ports) > 0 {
		changes = append(changes, message{kind: newElements, flags: syscall.NLM_F_CREATE, attributes: elements(id, ports)})
	}
	if len(changes) == 0 {
		return nil
	}
	if err := f.kernel.send(changes...); err != nil {
		return fmt.Errorf("change ports in the firewall: %w", err)
	}
	f.allowed[id] = ports
	return nil
}

func (f *Firewall) close() error { return f.kernel.close() }

// table replaces what an earlier daemon may have left.
func table(first, last uint32) []message {
	create := message{kind: newTable, flags: syscall.NLM_F_CREATE, attributes: join(text(1, tableName), number(2, tableOwned|tablePersists))}
	messages := []message{
		create, {kind: deleteTable, attributes: text(1, tableName)}, create,
		{kind: newChain, flags: syscall.NLM_F_CREATE, attributes: join(
			text(1, tableName), text(3, chainName), nested(4, number(1, hookOutput), number(2, 0)), number(5, accept), text(7, "filter"))},
		{kind: newSet, flags: syscall.NLM_F_CREATE, attributes: join(
			text(1, tableName), text(2, setName), number(3, 0), number(4, elementType), number(5, elementSize), number(10, 1))},
	}
	for _, rule := range rules(first, last) {
		messages = append(messages, message{
			kind: newRule, flags: syscall.NLM_F_CREATE | syscall.NLM_F_APPEND,
			attributes: join(text(1, tableName), text(2, chainName), nested(4, rule...)),
		})
	}
	return messages
}

// rules are tried in order. Packets to any address of the machine itself go through its loopback interface.
func rules(first, last uint32) [][][]byte {
	isTCP := join(loadMeta(metaProtocol), compare(equal, []byte{syscall.IPPROTO_TCP}))
	isApplication := join(loadMeta(metaUser), toBigEndian(), compare(greaterOrEqual, big32(first)), compare(lessOrEqual, big32(last)))
	return [][][]byte{
		{loadMeta(metaOutputType), compare(notEqual, native16(syscall.ARPHRD_LOOPBACK)), verdict(accept)},
		// Answers to those who have connected to the application.
		{loadDirection(), compare(equal, []byte{directionReply}), verdict(accept)},
		{loadPort(register), compare(equal, big16(nameServerPort)), verdict(accept)},
		{isTCP, loadMeta(metaUser), loadPort(register + 1), lookup(), verdict(accept)},
		// Without an answer, programs would wait.
		{isTCP, isApplication, resetTCP()},
		{isApplication, verdict(drop)},
	}
}

// elementSize is that of an ID and a port, each of which fills a register.
const elementSize = 8

// elementType means the same to the program nft, which cannot list any rules of the machine without it.
const elementType = typeUser<<typeBits | typePort

func elements(id uint32, ports []uint16) []byte {
	var list [][]byte
	for _, port := range ports {
		key := binary.NativeEndian.AppendUint32(nil, id)
		key = append(key, big16(port)...)
		key = append(key, 0, 0)
		list = append(list, nested(1, nested(1, attribute(1, key))))
	}
	return join(text(1, tableName), text(2, setName), nested(3, list...))
}
