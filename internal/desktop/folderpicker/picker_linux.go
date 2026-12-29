// Purpose: Select a local desktop folder through XDG portals.
// Pattern: Platform adapter with one owned D-Bus connection per user action.
// Usage: Pick uses the portal on Linux.
// Related: internal/desktop/folderpicker/picker.go.
package folderpicker

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	diag "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	"github.com/keonho-kim/meca/internal/diagnostics/fault"
)

func pick(ctx context.Context) (string, error) {
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return "", fault.New(diag.Unavailable, diag.FolderPickerUnavailable)
	}
	defer conn.Close()
	const service = "org.freedesktop.portal.Desktop"
	const request = "org.freedesktop.portal.Request"
	token := "meca_" + rand.Text()
	sender := strings.ReplaceAll(strings.TrimPrefix(conn.Names()[0], ":"), ".", "_")
	handle := dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + token)
	options := []dbus.MatchOption{dbus.WithMatchSender(service), dbus.WithMatchObjectPath(handle), dbus.WithMatchInterface(request), dbus.WithMatchMember("Response")}
	// Subscribe before opening the dialog, so an immediate response cannot be lost.
	if err := conn.AddMatchSignalContext(ctx, options...); err != nil {
		return "", err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = conn.RemoveMatchSignalContext(cleanup, options...)
	}()
	signals := make(chan *dbus.Signal, 1)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	object := conn.Object(service, "/org/freedesktop/portal/desktop")
	var returned dbus.ObjectPath
	err = object.CallWithContext(ctx, "org.freedesktop.portal.FileChooser.OpenFile", 0, "", diag.Text(diag.FolderPickerTitle), map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(token), "directory": dbus.MakeVariant(true), "multiple": dbus.MakeVariant(false),
	}).Store(&returned)
	if err != nil {
		var busError dbus.Error
		if errors.As(err, &busError) && (busError.Name == "org.freedesktop.DBus.Error.ServiceUnknown" || busError.Name == "org.freedesktop.DBus.Error.NameHasNoOwner" || busError.Name == "org.freedesktop.DBus.Error.UnknownMethod") {
			return "", fault.New(diag.Unavailable, diag.FolderPickerUnavailable)
		}
		return "", err
	}
	if returned != handle {
		return "", fault.New(diag.Internal, diag.FolderPickerFailed)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = conn.Object(service, handle).CallWithContext(cleanup, request+".Close", 0).Err
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case signal := <-signals:
		if signal == nil || len(signal.Body) != 2 {
			return "", fault.New(diag.Internal, diag.FolderPickerFailed)
		}
		var response uint32
		var values map[string]dbus.Variant
		if err := dbus.Store(signal.Body, &response, &values); err != nil {
			return "", err
		}
		if response == 1 {
			return "", nil
		}
		var uris []string
		if response != 0 || values["uris"].Store(&uris) != nil || len(uris) != 1 {
			return "", fault.New(diag.Internal, diag.FolderPickerFailed)
		}
		return localURI(uris[0])
	}
}

func localURI(raw string) (string, error) {
	uri, err := url.Parse(raw)
	if err != nil || uri.Scheme != "file" || uri.Host != "" && uri.Host != "localhost" || uri.User != nil || uri.RawQuery != "" || uri.Fragment != "" || uri.Opaque != "" {
		return "", fault.New(diag.Internal, diag.FolderPickerFailed)
	}
	return uri.Path, nil
}
