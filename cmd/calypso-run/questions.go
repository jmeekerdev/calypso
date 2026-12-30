package main

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/jmeekerdev/calypso/internal/busfilter"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/portal"
	"github.com/jmeekerdev/calypso/internal/proxy"
)

// mayRecord waits until the user has decided about the microphone.
func mayRecord(address string) (bool, error) { return ask(address, portal.MayRecord()) }

// ask asks the portal, which knows the application by this process, and waits until the user has decided.
func ask(address string, question dbus.Message) (bool, error) {
	bus, err := dbus.Connect(address, func(dbus.Message) (dbus.Answer, error) {
		return dbus.Answer{}, errors.New("there is nothing to call here")
	})
	if err != nil {
		return false, err
	}
	defer func() { _ = bus.Close() }()
	go func() { _ = bus.Serve() }()
	ctx := context.Background()
	if _, err := bus.Greet(ctx); err != nil {
		return false, err
	}
	result, err := bus.Await(ctx, question)
	if err != nil || len(result) != 1 {
		return false, errors.Join(errors.New("the portal does not answer"), err)
	}
	allowed, _ := result[0].(bool)
	return allowed, nil
}

// connect is the only way of an application to other hosts, if it has no network.
func connect(listener *os.File, allowed []string) (end func(), err error) {
	bus := busfilter.Address(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), os.Getenv("XDG_RUNTIME_DIR"))
	return proxy.Proxy{
		Allowed: allowed, Addresses: net.InterfaceAddrs,
		Ask: func(host string) (bool, error) { return ask(bus, portal.MayConnect(host)) },
	}.Serve(listener)
}
