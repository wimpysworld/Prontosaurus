// Package appearance tells whether a Linux desktop prefers dark, from the
// desktop portal. It starts no other program.
package appearance

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	portal    = "org.freedesktop.portal.Desktop"
	object    = "/org/freedesktop/portal/desktop"
	settings  = "org.freedesktop.portal.Settings"
	namespace = "org.freedesktop.appearance"
	key       = "color-scheme"

	prefersDark = uint32(1) // 0 is no preference, and 2 is light.
)

// Watch reports whether the desktop prefers dark, and then each change. It
// closes the channel when nothing more comes, for example without a session bus
// or a portal. It stops when ctx ends.
func Watch(ctx context.Context) <-chan bool {
	dark := make(chan bool)
	go func() {
		defer close(dark)
		_ = watch(ctx, dark) // Without an answer, the caller keeps its own choice.
	}()
	return dark
}

func watch(ctx context.Context, dark chan<- bool) error {
	address := os.Getenv("DBUS_SESSION_BUS_ADDRESS")
	if dir := os.Getenv("XDG_RUNTIME_DIR"); address == "" && dir != "" {
		address = "unix:path=" + dbus.EscapeBusAddressValue(dir+"/bus")
	}
	if address == "" {
		return errors.New("there is no session bus")
	}
	// ConnectSessionBus can start dbus-launch, and Connect does not.
	bus, err := dbus.Connect(address, dbus.WithContext(ctx))
	if err != nil {
		return err
	}
	defer func() { _ = bus.Close() }()

	// Ask for the changes before the value, so that no change is lost.
	changes := make(chan *dbus.Signal, 8)
	bus.Signal(changes)
	if err := bus.AddMatchSignalContext(ctx,
		dbus.WithMatchSender(portal), dbus.WithMatchObjectPath(object),
		dbus.WithMatchInterface(settings), dbus.WithMatchMember("SettingChanged"),
		dbus.WithMatchArg(0, namespace), dbus.WithMatchArg(1, key),
	); err != nil {
		return err
	}
	now, err := read(ctx, bus)
	if err != nil {
		return err
	}
	for {
		select {
		case dark <- now:
		case <-ctx.Done():
			return ctx.Err()
		}
		for changed := false; !changed; {
			s, open := <-changes
			if !open {
				return nil
			}
			if s.Name == settings+".SettingChanged" && len(s.Body) == 3 {
				now, changed = isDark(s.Body[2]), true
			}
		}
	}
}

func read(ctx context.Context, bus *dbus.Conn) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second) // The bus can have to start the portal.
	defer cancel()
	var v dbus.Variant
	err := bus.Object(portal, object).CallWithContext(ctx, settings+".ReadOne", 0, namespace, key).Store(&v)
	var refused dbus.Error
	if errors.As(err, &refused) && refused.Name == "org.freedesktop.DBus.Error.UnknownMethod" {
		// Version 1 of the portal has only Read.
		err = bus.Object(portal, object).CallWithContext(ctx, settings+".Read", 0, namespace, key).Store(&v)
	}
	return isDark(v), err
}

// isDark opens each variant, because Read puts the value in two.
func isDark(value any) bool {
	for {
		v, ok := value.(dbus.Variant)
		if !ok {
			return value == prefersDark
		}
		value = v.Value()
	}
}
