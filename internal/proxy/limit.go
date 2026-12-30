package proxy

import (
	"net"
	"sync"
)

// limited lets further connections wait while there are too many.
type limited struct {
	net.Listener
	places chan struct{}
}

// place is a connection that makes room for another one when it closes.
type place struct {
	*net.TCPConn
	leave func()
}

func (l *limited) Accept() (net.Conn, error) {
	l.places <- struct{}{}
	connection, err := l.Listener.Accept()
	if err != nil {
		<-l.places
		return nil, err
	}
	return &place{connection.(*net.TCPConn), sync.OnceFunc(func() { <-l.places })}, nil
}

func (p *place) Close() error {
	defer p.leave()
	return p.TCPConn.Close()
}
