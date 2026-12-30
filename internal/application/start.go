package application

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
)

// Client asks the daemon on behalf of a user.
type Client struct {
	Path string
	// Accept finds somebody who listens on the sockets of an offer, by their names, until the returned function is called.
	Accept func(offer Offer, sockets map[string]*os.File) (accepted []string, end func(), err error)
	// Attach connects the user with a running application that reads its input. The terminal is nil if the input is something else.
	Attach func(terminal *os.File) (Attachment, error)
	// Connect answers at a socket through which the application reaches other hosts, until the returned function is called.
	Connect func(proxy *os.File, allowed []string) (end func(), err error)
}

// Attachment is the connection of the user's terminal with that of an application.
type Attachment interface {
	// Suspend returns once the user continues the application.
	Suspend()
	// Finish waits for the last output.
	Finish()
}

// Run starts an application and returns its exit status once it has ended. Signals are passed on meanwhile.
// The named files belong to those in the request.
func (c Client) Run(r Request, streams [Streams]*os.File, signals <-chan os.Signal, named ...*os.File) (int, error) {
	connection, err := c.connect()
	if err != nil {
		return 0, err
	}
	defer func() { _ = connection.Close() }()
	if err := connection.Send(r, append(streams[:], named...)...); err != nil {
		return 0, err
	}
	end, err := c.prepare(connection)
	if err != nil {
		return 0, err
	}
	defer end()
	attached, disconnect, err := c.attach(connection)
	if err != nil {
		return 0, err
	}
	defer disconnect()
	go func() {
		for number := range signals {
			_ = connection.Send(Signal{Number: number.(syscall.Signal)})
		}
	}()
	return wait(connection, attached)
}

// attach returns once the application runs. Without input, there is nothing to connect.
func (c Client) attach(connection Connection) (attached Attachment, disconnect func(), err error) {
	var started Started
	files, err := connection.Receive(&started)
	if err != nil {
		return nil, nil, fmt.Errorf("the daemon did not start it: %w", err)
	}
	if started.Error != "" || len(files) != started.files() {
		CloseAll(files)
		return nil, nil, errors.New(cmp.Or(started.Error, "the daemon did not send the terminal or the proxy"))
	}
	disconnect = func() {}
	if started.Proxy != nil {
		proxy := files[len(files)-1]
		disconnect, err = c.Connect(proxy, started.Proxy.Hosts)
		if err := errors.Join(err, proxy.Close()); err != nil {
			CloseAll(files[:len(files)-1])
			return nil, nil, fmt.Errorf("start the proxy: %w", err)
		}
	}
	switch {
	case started.Terminal:
		attached, err = c.Attach(files[0])
	case started.Input:
		attached, err = c.Attach(nil)
	}
	if err != nil {
		disconnect()
	}
	return attached, disconnect, err
}

// files is how many come with the message. The terminal is the first one.
func (s Started) files() (count int) {
	if s.Terminal {
		count++
	}
	if s.Proxy != nil {
		count++
	}
	return count
}

// wait returns the exit status, and lets the user continue an application that has stopped.
func wait(connection Connection, attached Attachment) (int, error) {
	if attached != nil {
		defer attached.Finish()
	}
	for {
		var ended Ended
		if _, err := connection.Expect(&ended, 0); err != nil {
			return 0, fmt.Errorf("the daemon did not tell how it ended: %w", err)
		}
		switch {
		case ended.Stopped:
			if attached != nil {
				attached.Suspend()
			}
			if err := connection.Send(Signal{Number: syscall.SIGCONT}); err != nil {
				return 0, err
			}
		case ended.Problem != "":
			return ended.Status, errors.New(ended.Problem)
		default:
			return ended.Status, nil
		}
	}
}

// prepare connects the application with what is there of the desktop, the message bus and PipeWire.
func (c Client) prepare(connection Connection) (end func(), err error) {
	var offer Offer
	files, err := connection.Receive(&offer)
	if err != nil {
		return nil, fmt.Errorf("the daemon did not answer: %w", err)
	}
	defer CloseAll(files)
	if offer.Error != "" {
		return nil, errors.New(offer.Error)
	}
	if len(files) != len(offer.Sockets) {
		return nil, errors.New("the daemon did not send all sockets")
	}
	sockets := map[string]*os.File{}
	for i, name := range offer.Sockets {
		sockets[name] = files[i]
	}
	accepted, end, err := c.Accept(offer, sockets)
	if err != nil {
		return nil, err
	}
	remembered, open := reopen(offer.Remembered)
	defer CloseAll(open)
	if err := connection.Send(Decision{Sockets: accepted, Files: remembered}, open...); err != nil {
		end()
		return nil, err
	}
	return end, nil
}

// reopen leaves out what is not there anymore.
func reopen(paths []string) (present []string, files []*os.File) {
	for _, path := range paths[max(0, len(paths)-MostFiles):] {
		if file, err := OpenOwn(path); err == nil {
			present, files = append(present, path), append(files, file)
		}
	}
	return present, files
}

func (c Client) connect() (Connection, error) {
	socket, err := net.DialUnix("unixpacket", nil, &net.UnixAddr{Name: c.Path, Net: "unixpacket"})
	if err != nil {
		return Connection{}, fmt.Errorf("reach the daemon: %w", err)
	}
	return NewConnection(socket), nil
}

// ask sends the only request of a connection and waits for the answer.
func (c Client) ask(r Request, answer any, files ...*os.File) error {
	connection, err := c.connect()
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()
	if err := connection.Send(r, files...); err != nil {
		return err
	}
	if _, err := connection.Expect(answer, 0); err != nil {
		return fmt.Errorf("the daemon did not answer: %w", err)
	}
	return nil
}
