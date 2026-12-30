// Package dbus lets our own programs offer services on the message bus.
package dbus

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	bus          = "org.freedesktop.DBus"
	busPath      = ObjectPath("/org/freedesktop/DBus")
	callTimeout  = 10 * time.Second
	primaryOwner = uint32(1) // The answer to a request for a name that nobody else has.
	doNotQueue   = uint32(4)
	accepted     = "OK "
)

// Error is a failure that the other side reports, or that a handler returns to its caller.
type Error struct{ Name, Text string }

func (e Error) Error() string { return e.Name + ": " + e.Text }

// Answer is the result of a call.
type Answer struct {
	Signature Signature
	Values    []any
	// Files are sent along and closed afterwards. Values refer to them with File.
	Files []*os.File
	// After runs once the answer is on its way.
	After func()
}

// Handler answers calls from others. Each call has a goroutine of its own. Files that came with it are closed afterwards.
type Handler func(call Message) (Answer, error)

// Connection is a member of the bus.
type Connection struct {
	stream  *Stream
	handler Handler
	// Signals gets those that were asked for with Follow, one after the other. It must be set before Serve, and must not wait for the bus.
	Signals func(Message)

	mutex   sync.Mutex // Protects the fields below.
	serial  uint32
	waiting map[uint32]chan Message
	closed  error
}

// Connect joins the bus at a socket. Serve must run for calls to work.
func Connect(path string, handler Handler) (*Connection, error) {
	socket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	c := &Connection{stream: NewStream(socket), handler: handler, waiting: map[uint32]chan Message{}}
	if _, err := c.stream.Join(); err != nil {
		return nil, errors.Join(err, socket.Close())
	}
	return c, nil
}

// Close leaves the bus.
func (c *Connection) Close() error { return c.stream.Close() }

// authenticate relies on the kernel, which tells the bus who is at the other end.
func authenticate(socket *net.UnixConn, input *bufio.Reader) (identity string, err error) {
	if err := socket.SetDeadline(time.Now().Add(callTimeout)); err != nil {
		return "", err
	}
	user := hex.EncodeToString([]byte(strconv.Itoa(os.Getuid())))
	for _, step := range []struct{ send, want string }{
		{"\x00AUTH EXTERNAL " + user, accepted}, {"NEGOTIATE_UNIX_FD", "AGREE_UNIX_FD"},
	} {
		if _, err := socket.Write([]byte(step.send + "\r\n")); err != nil {
			return "", err
		}
		line, err := input.ReadString('\n')
		if err != nil {
			return "", err
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), step.want)
		if !ok {
			return "", fmt.Errorf("the bus refuses the connection: %q", strings.TrimSpace(line))
		}
		if step.want == accepted {
			identity = rest
		}
	}
	if _, err := socket.Write([]byte("BEGIN\r\n")); err != nil {
		return "", err
	}
	return identity, socket.SetDeadline(time.Time{})
}

// Serve handles messages until the connection ends.
func (c *Connection) Serve() error {
	defer c.stream.Release()
	for {
		p, err := c.stream.Receive()
		if err != nil {
			c.fail(err)
			return err
		}
		// The bus has let the message pass, so only its sender may suffer from values that we refuse.
		if p.Body, err = p.Values(); err != nil {
			c.refuse(p, err)
			p.Close()
			continue
		}
		switch p.Kind {
		case Call:
			go c.answer(p)
			continue
		case Reply, Failure:
			c.deliver(p.Message)
		case Signal:
			if c.Signals != nil {
				c.Signals(p.Message)
			}
		}
		p.Close() // Nobody expects files in others.
	}
}

// refuse tells whoever waits for a message, on either side, that its values are damaged.
func (c *Connection) refuse(p Packet, problem error) {
	failure := Message{Kind: Failure, ErrorName: bus + ".Error.InvalidArgs", Signature: "s", Body: []any{problem.Error()}}
	switch {
	case p.Kind == Call && !p.Quiet:
		failure.ReplyTo, failure.Destination = p.Serial, p.Sender
		// Sending can wait for the bus, and receiving must not.
		go func() { _ = c.send(failure) }()
	case p.Kind == Reply || p.Kind == Failure:
		failure.ReplyTo = p.ReplyTo
		c.deliver(failure)
	}
}

func (c *Connection) fail(err error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.closed = err
	for serial, waiting := range c.waiting {
		close(waiting)
		delete(c.waiting, serial)
	}
}

func (c *Connection) deliver(m Message) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if waiting := c.waiting[m.ReplyTo]; waiting != nil {
		waiting <- m
		delete(c.waiting, m.ReplyTo)
	}
}

func (c *Connection) answer(call Packet) {
	defer call.Close()
	answer, err := c.handler(call.Message)
	defer func() {
		for _, file := range answer.Files {
			_ = file.Close()
		}
		if answer.After != nil {
			answer.After()
		}
	}()
	if call.Quiet {
		return
	}
	reply := Message{Kind: Reply, ReplyTo: call.Serial, Destination: call.Sender, Signature: answer.Signature, Body: answer.Values, Files: answer.Files}
	if err != nil {
		var known Error
		if !errors.As(err, &known) {
			known = Error{bus + ".Error.Failed", err.Error()}
		}
		reply.Kind, reply.ErrorName, reply.Signature, reply.Body, reply.Files = Failure, known.Name, "s", []any{known.Text}, nil
	}
	// If this fails, the connection is gone, which Serve reports.
	_ = c.send(reply)
}

// Call sends a request and waits for the answer, which programs give at once.
func (c *Connection) Call(ctx context.Context, m Message) ([]any, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	return c.Await(ctx, m)
}

// Await sends a request and waits as long as the context allows, for example until a person has decided.
func (c *Connection) Await(ctx context.Context, m Message) ([]any, error) {
	m.Kind = Call
	waiting := make(chan Message, 1)
	c.mutex.Lock()
	if c.closed != nil {
		c.mutex.Unlock()
		return nil, c.closed
	}
	c.serial++
	m.Serial = c.serial
	c.waiting[m.Serial] = waiting
	c.mutex.Unlock()
	if err := c.write(m); err != nil {
		return nil, err
	}
	select {
	case reply, open := <-waiting:
		if !open {
			return nil, errors.New("the bus is gone")
		}
		return reply.result()
	case <-ctx.Done():
		c.mutex.Lock()
		delete(c.waiting, m.Serial)
		c.mutex.Unlock()
		return nil, fmt.Errorf("%s: %w", m.Member, ctx.Err())
	}
}

func (m Message) result() ([]any, error) {
	if m.Kind != Failure {
		return m.Body, nil
	}
	text := ""
	if len(m.Body) > 0 {
		text, _ = m.Body[0].(string)
	}
	return nil, Error{m.ErrorName, text}
}

// Emit sends a signal to everyone who listens.
func (c *Connection) Emit(path ObjectPath, name, member string, signature Signature, values ...any) error {
	return c.Tell("", path, name, member, signature, values...)
}

// Tell sends a signal to one member of the bus.
func (c *Connection) Tell(destination string, path ObjectPath, name, member string, signature Signature, values ...any) error {
	return c.send(Message{Kind: Signal, Quiet: true, Destination: destination, Path: path, Interface: name, Member: member, Signature: signature, Body: values})
}

// Follow asks the bus for signals that match a rule.
func (c *Connection) Follow(ctx context.Context, rule string) error {
	_, err := c.callBus(ctx, "AddMatch", "s", rule)
	return err
}

func (c *Connection) send(m Message) error {
	c.mutex.Lock()
	c.serial++
	m.Serial = c.serial
	c.mutex.Unlock()
	return c.write(m)
}

func (c *Connection) write(m Message) error {
	p, err := Pack(m)
	if err != nil {
		return err
	}
	return c.stream.Send(p)
}

// Greet introduces this program to the bus, and returns the name that it gets there.
func (c *Connection) Greet(ctx context.Context) (string, error) {
	result, err := c.callBus(ctx, "Hello", "")
	if err != nil || len(result) != 1 {
		return "", errors.Join(errors.New("the bus does not answer"), err)
	}
	name, _ := result[0].(string)
	return name, nil
}

// Join introduces this program to the bus and takes a name, under which others can call it.
func (c *Connection) Join(ctx context.Context, name string) error {
	if _, err := c.Greet(ctx); err != nil {
		return err
	}
	return c.Own(ctx, name)
}

// Own takes a name.
func (c *Connection) Own(ctx context.Context, name string) error {
	result, err := c.callBus(ctx, "RequestName", "su", name, doNotQueue)
	if err != nil {
		return err
	}
	if len(result) != 1 || result[0] != primaryOwner {
		return fmt.Errorf("another program has the name %s", name)
	}
	return nil
}

// Caller is who has sent a message, according to the kernel.
type Caller struct{ UID, PID uint32 }

// Identify finds out who has sent a message.
func (c *Connection) Identify(ctx context.Context, sender string) (Caller, error) {
	result, err := c.callBus(ctx, "GetConnectionCredentials", "s", sender)
	if err != nil {
		return Caller{}, err
	}
	var caller Caller
	known := false
	if len(result) == 1 {
		entries, _ := result[0].([]any)
		for _, item := range entries {
			entry, _ := item.(Entry)
			value, _ := entry.Value.(Variant)
			number, ok := value.Value.(uint32)
			switch entry.Key {
			case "UnixUserID":
				caller.UID, known = number, ok
			case "ProcessID":
				caller.PID = number
			}
		}
	}
	if !known {
		return Caller{}, errors.New("the bus does not know who is calling")
	}
	return caller, nil
}

func (c *Connection) callBus(ctx context.Context, member string, signature Signature, values ...any) ([]any, error) {
	return c.Call(ctx, Message{Destination: bus, Path: busPath, Interface: bus, Member: member, Signature: signature, Body: values})
}
