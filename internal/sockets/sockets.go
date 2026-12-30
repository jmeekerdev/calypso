// Package sockets connects isolated applications with sockets outside.
package sockets

import (
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

const (
	// mostConnections is far above what programs need.
	mostConnections = 64
	// patience slows down programs that try again at once when nobody listens outside.
	patience = time.Second
)

// Serve hands each connection to a listening socket over to a function of its own, until the returned one is called.
func Serve(listening *os.File, connect func(*net.UnixConn)) (end func(), err error) {
	listener, err := net.FileListener(listening)
	if err != nil {
		return nil, err
	}
	unix, ok := listener.(*net.UnixListener)
	if !ok {
		return nil, errors.Join(errors.New("the socket for the application is of another kind"), listener.Close())
	}
	go func() {
		places := make(chan struct{}, mostConnections)
		for {
			places <- struct{}{}
			socket, err := unix.AcceptUnix()
			if err != nil {
				return
			}
			go func() {
				defer func() { <-places }()
				connect(socket)
			}()
		}
	}()
	return func() { _ = unix.Close() }, nil
}

// To passes on what an application and the socket at a path say to each other. Open files do not get through.
func To(path string) func(*net.UnixConn) {
	return func(inside *net.UnixConn) {
		defer func() { _ = inside.Close() }()
		outside, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
		if err != nil {
			time.Sleep(patience)
			return
		}
		defer func() { _ = outside.Close() }()
		var directions sync.WaitGroup
		directions.Go(func() { pass(outside, inside) })
		pass(inside, outside)
		directions.Wait()
	}
}

// pass also passes on the end. Either side may be gone, which the other one notices.
func pass(to, from *net.UnixConn) {
	_, _ = io.Copy(to, from)
	_, _ = to.CloseWrite(), from.CloseRead()
}
