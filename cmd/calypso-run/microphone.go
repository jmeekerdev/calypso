package main

import (
	"context"
	"errors"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/portal"
)

// mayRecord asks the portal, which knows the application by this process, and waits until the user has decided.
func mayRecord(address string) (bool, error) {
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
	result, err := bus.Await(ctx, portal.MayRecord())
	if err != nil || len(result) != 1 {
		return false, errors.Join(errors.New("the portal does not answer"), err)
	}
	allowed, _ := result[0].(bool)
	return allowed, nil
}
