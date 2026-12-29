//go:build linux && !android

// Purpose: Bound acquisition of the desktop clipboard before transferring it to the native owner.
// Pattern: Reuse bounded display connections and the upstream selection publishers.
// Usage: MECA calls PublishText when the desktop has no working clipboard utility.
// Related: third_party/clipboard/image_wayland_linux.go, third_party/clipboard/image_x11_wire_linux.go, third_party/clipboard/LICENSE.
package clipboard

import (
	"context"
	"os"
	"time"
)

// PublishText keeps the selection available until the next owner replaces it.
// Cancellation applies only until the display acknowledges the transfer.
func PublishText(ctx context.Context, body []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if err := publishWayland(ctx, body); err == nil || os.Getenv("DISPLAY") == "" {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	x, err := openImageX11(ctx)
	if err != nil {
		return err
	}
	// ChangeProperty uses six header words and a 16-bit length in four-byte units.
	// Never publish ownership for a request the X server cannot receive.
	if len(body) > x.maxRequest-24 {
		x.close()
		return ErrUnavailable
	}
	owner := &x11conn{c: x.c, r: x.r, win: x.win, seq: x.seq, atoms: make(map[string]uint32)}
	target, _ := x11TargetFor(FmtText)
	_, err = owner.publishSelection(selClipboard, []x11Payload{{target: target, buf: body}}, 0)
	if !x.stop() {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	return x.c.SetDeadline(time.Time{})
}

func publishWayland(ctx context.Context, body []byte) error {
	w, err := openImageWayland(ctx)
	if err != nil {
		return err
	}
	manager, device, err := w.bindDevice()
	if err != nil {
		w.close()
		return err
	}
	offer := make(map[string][]byte, len(textMIMEs))
	for _, mime := range textMIMEs {
		offer[mime] = body
	}
	_, err = w.publishSelection(manager, device, selClipboard, textMIMEs, offer, 0)
	if !w.stop() {
		return ctx.Err()
	}
	if err != nil {
		w.close()
		return err
	}
	return w.c.SetDeadline(time.Time{})
}
