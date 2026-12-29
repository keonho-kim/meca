// Purpose: Keep asynchronous image paste, queue editing and interrupted draft restoration lossless.
// Pattern: Event-loop and owned-worker contract tests with a fake clipboard.
// Usage: go test -race ./internal/tui/session -run TestImagePaste.
// Related: internal/tui/session/image_paste.go, internal/tui/composer/queue/state.go.
package session

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v3"

	"github.com/keonho-kim/meca/internal/agent/media"
	"github.com/keonho-kim/meca/internal/media/imagefile"
	"github.com/keonho-kim/meca/internal/provider/connection"
)

func TestImagePasteDraftQueueAndRestore(t *testing.T) {
	a := screenFixture(t)
	image, _ := media.New("clipboard.png", "image/png", "png", 64, 32, []byte("compressed image"))
	a.opts.ReadImage = func(context.Context) (media.Image, error) { return image, nil }
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModAlt))
	a.receive(<-a.events)
	a.workers.Wait()
	if len(a.compose.images) != 1 || a.compose.editor.String() != "" {
		t.Fatal("image paste changed text or lost pixels")
	}
	a.render()
	if got := screenLine(a.screen, a.inputRegion.y, 80); !strings.Contains(got, "[IMAGE:1]") {
		t.Fatal("image token not visible inside the input")
	}
	a.reserveMessage("")
	if len(a.compose.images) != 0 || len(a.compose.queued.Messages) != 1 || len(a.compose.queued.Messages[0].Images) != 1 {
		t.Fatal("queue lost image-only request")
	}
	a.navigatePending(-1)
	if !a.compose.queued.Save("", a.compose.images...) {
		t.Fatal("image-only request cannot be saved")
	}
	a.restorePending()
	if len(a.compose.images) != 1 || len(a.compose.queued.Messages) != 0 {
		t.Fatal("interruption lost attachment")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyBackspace2, "", 0))
	if len(a.compose.images) != 0 {
		t.Fatal("image remove retained bytes")
	}
}

func TestImagePasteRejectsStaleDraft(t *testing.T) {
	a := screenFixture(t)
	image, _ := media.New("clipboard.png", "image/png", "png", 1, 1, []byte("snapshot"))
	a.clearDraftImages()
	a.receiveImagePaste(&imagePasteNotice{Images: []media.Image{image}, Epoch: 0})
	if len(a.compose.images) != 0 {
		t.Fatal("stale paste crossed into a different draft")
	}
}

func TestLocalClipboardControlKey(t *testing.T) {
	a := screenFixture(t)
	image, _ := media.New("clipboard.png", "image/png", "png", 1, 1, []byte("snapshot"))
	a.opts.ReadImage = func(context.Context) (media.Image, error) { return image, nil }
	a.modifiers = func() tcell.ModMask { return tcell.ModAlt }
	a.keyEvent(tcell.NewEventKey(tcell.KeyRune, "√", 0))
	a.receive(<-a.events)
	a.workers.Wait()
	if len(a.compose.images) != 1 {
		t.Fatal("Option+V did not attach")
	}
	a.clearDraftImages()
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlV, "", tcell.ModCtrl))
	if a.imagePasteBusy {
		a.receive(<-a.events)
		a.workers.Wait()
	}
	if (len(a.compose.images) > 0) != localMac() || a.compose.editor.String() != "" {
		t.Fatal("unexpected Ctrl+V behavior")
	}
}

func TestForwardedPasteKeysDoNotReadClipboardOrTypeV(t *testing.T) {
	a := screenFixture(t)
	a.compose.editor.Set("draft")
	a.opts.ReadImage = func(context.Context) (media.Image, error) {
		t.Error("a forwarded shortcut read the clipboard")
		return media.Image{}, nil
	}
	for _, key := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyRune, "V", tcell.ModCtrl|tcell.ModShift),
		tcell.NewEventKey(tcell.KeyRune, "v", tcell.ModMeta),
	} {
		a.keyEvent(key)
		if a.imagePasteBusy || a.compose.editor.String() != "draft" {
			t.Fatalf("shortcut changed draft before receiving a paste: %s", key.Name())
		}
	}
	a.pasteBoundary(true)
	typeInput(a, " vV")
	a.pasteBoundary(false)
	if a.imagePasteBusy || a.compose.editor.String() != "draft vV" {
		t.Fatal("ordinary paste did not preserve the supplied text")
	}
}

func TestImagePasteHintsFollowModelCapability(t *testing.T) {
	a := screenFixture(t)
	if len(a.appendImageShortcuts(nil)) != 0 {
		t.Fatal("unavailable image hint changed the base footer")
	}
	a.connection.selection.Details = &connection.ModelInfo{ImageInput: connection.DeclaredImageInput(true, "fixture")}
	if keys := a.appendImageShortcuts(nil); len(keys) != 1 || keys[0].Key != platformKey("Alt+V", "Ctrl+V") || keys[0].Label != "Paste image" {
		t.Fatal("vision model has no paste hint")
	}
	a.connection.selection.Details = nil
	image, _ := media.New("draft.png", "image/png", "png", 1, 1, []byte("image"))
	a.compose.images = []media.Image{image}
	if keys := a.appendImageShortcuts(nil); len(keys) != 1 || keys[0].Key != "Backspace" || keys[0].Label != "Remove image" {
		t.Fatal("draft attachment cannot be removed before model selection")
	}
}

func TestImageTokensStayOutOfEditableText(t *testing.T) {
	a := screenFixture(t)
	image, _ := media.New("screen.png", "image/png", "png", 2, 1, []byte("pixels"))
	a.compose.images = []media.Image{image, image}
	a.compose.editor.Set("한글 caption")
	a.render()
	row := a.inputRegion.y
	if got := screenLine(a.screen, row, 80); !strings.Contains(got, "> [IMAGE:1] [IMAGE:2] 한글 caption") {
		t.Fatal(got)
	}
	if a.compose.editor.String() != "한글 caption" {
		t.Fatal("image token entered request text")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyBackspace, "", 0))
	if len(a.compose.images) != 2 || a.compose.editor.String() != "한글 captio" {
		t.Fatal("backspace within the caption did not edit the caption")
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyHome, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyBackspace, "", 0))
	if len(a.compose.images) != 1 || a.compose.editor.String() != "한글 captio" {
		t.Fatal("backspace at the start of the caption did not remove the last image")
	}
	a.render()
	if got := screenLine(a.screen, a.inputRegion.y, 80); strings.Contains(got, "[IMAGE:2]") || !strings.Contains(got, "[IMAGE:1]") {
		t.Fatal(got)
	}
	a.keyEvent(tcell.NewEventKey(tcell.KeyEnd, "", 0))
	a.keyEvent(tcell.NewEventKey(tcell.KeyBackspace, "", tcell.ModAlt))
	a.render()
	if got := screenLine(a.screen, a.inputRegion.y, 80); strings.Contains(got, "IMAGE") {
		t.Fatal(got)
	}
}

func TestTerminalRasterPaste(t *testing.T) {
	a := screenFixture(t)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	value := base64.StdEncoding.EncodeToString(b.Bytes())
	wrapped := value[:40] + "\n" + value[40:]
	a.compose.editor.Set("Review ")
	a.pasteBoundary(true)
	a.pasted.text.WriteString(wrapped)
	a.pasteBoundary(false)
	if !a.imagePasteBusy {
		t.Fatal("raster treated as text")
	}
	a.receive(<-a.events)
	if len(a.compose.images) != 1 || a.compose.editor.String() != "Review " || !bytes.Equal(a.compose.images[0].Data, b.Bytes()) {
		t.Fatal("lost paste")
	}
	caption, data := imagefile.SplitRasterPaste("Review " + wrapped + "\n\nDetails")
	if caption != "Review \n\nDetails" || len(data) != 1 || data[0] != wrapped {
		t.Fatal("caption or image lost")
	}
	if summary := imagefile.HistoricalCaption("Review " + wrapped + "\n\nDetails"); !strings.Contains(summary, "Review") || !strings.Contains(summary, "Details") || strings.Contains(summary, wrapped) {
		t.Fatal("the summary must retain the caption without the raster payload")
	}
	if !a.attachTerminalPaste("data:image/png;base64," + value + "\n\n" + wrapped) {
		t.Fatal("multiple images left as text")
	}
	a.receive(<-a.events)
	if len(a.compose.images) != 3 || a.compose.editor.String() != "Review " {
		t.Fatal(len(a.compose.images))
	}
	// Invalid images cannot become prompt text. Keep the caption and earlier draft.
	broken := "context\n\n" + value + "\n\n" + value[:24] + "!"
	if imagefile.HistoricalCaption(broken) != broken {
		t.Fatal("ambiguous data was discarded")
	}
	if !a.attachTerminalPaste(broken) {
		t.Fatal("invalid raster interpreted as ordinary text")
	}
	a.receive(<-a.events)
	if len(a.compose.images) != 3 || strings.TrimSpace(a.compose.editor.String()) != "Review context" || a.status == "" {
		t.Fatal("corrupt image leaked into the draft or lost the caption")
	}
	a.compose.editor.Set("prefix ")
	paste := strings.Repeat(value+"\n\n", media.MaxImages+1) + "caption"
	if !a.attachTerminalPaste(paste) {
		t.Fatal("excess images treated as ordinary text")
	}
	a.receive(<-a.events)
	if len(a.compose.images) != 3 || a.compose.editor.String() != "prefix caption" {
		t.Fatal("rejected batch lost its caption or changed the attachments")
	}
	if _, raw := imagefile.SplitRasterPaste("`" + value + "`"); raw != nil {
		t.Fatal("literal image decoded")
	}
	_, literal := imagefile.SplitRasterPaste("const x = " + wrapped)
	if literal != nil {
		t.Fatal("literal paste treated as media")
	}
}

func TestTerminalImagePathsAndText(t *testing.T) {
	for _, key := range []string{"SSH_CONNECTION", "SSH_TTY", "SSH_CLIENT", "TMUX", "STY"} {
		t.Setenv(key, "")
	}
	a := screenFixture(t)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 4, 3))); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "한글 photo.png")
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	paste := func(text string) {
		a.pasteBoundary(true)
		for _, r := range text {
			a.pasteKey(tcell.NewEventKey(tcell.KeyRune, string(r), 0))
		}
		a.pasteBoundary(false)
		if a.imagePasteBusy {
			a.receive(<-a.events)
		}
	}
	u := url.URL{Scheme: "file", Path: path}
	for _, text := range []string{path, strings.ReplaceAll(path, " ", `\ `), "'" + path + "'", `"` + path + `"`, u.String()} {
		a.compose.editor.Set("caption")
		paste(text)
		if len(a.compose.images) != 1 || !bytes.Equal(a.compose.images[0].Data, b.Bytes()) || a.compose.editor.String() != "caption" {
			t.Fatalf("lost image or caption for %q", text)
		}
		a.clearDraftImages()
	}
	for _, text := range []string{"hello 한글", "open " + path, path + ".png", "file://remote" + path, "https://example.org/picture.png"} {
		a.compose.editor.Set("")
		paste(text)
		if len(a.compose.images) != 0 || a.compose.editor.String() != text {
			t.Fatal("text changed", text)
		}
	}
	a.compose.editor.Set("```\n")
	paste(path)
	if len(a.compose.images) != 0 || !strings.HasSuffix(a.compose.editor.String(), path) {
		t.Fatal("code block interpreted as an attachment")
	}
	a.compose.editor.Set("")
	a.opts.ReadImage = func(ctx context.Context) (media.Image, error) { return imagefile.Decode(ctx, "clipboard", b.Bytes()) }
	paste("plain clipboard text")
	if a.compose.editor.String() != "plain clipboard text" || len(a.compose.images) != 0 {
		t.Fatal("ordinary paste triggered clipboard fallback")
	}
	paste("")
	if len(a.compose.images) != 1 || a.compose.editor.String() != "plain clipboard text" {
		t.Fatal("local empty paste did not recover the clipboard image")
	}
	a.clearDraftImages()
	a.compose.editor.Set("")
	a.pasteBoundary(true)
	a.keyEvent(tcell.NewEventKey(tcell.KeyCtrlV, "", 0))
	a.pasteBoundary(false)
	if a.imagePasteBusy {
		t.Fatal("filtered control keys triggered clipboard fallback")
	}
	t.Setenv("SSH_TTY", "/dev/pts/1")
	paste("")
	paste(path)
	if len(a.compose.images) != 0 || a.compose.editor.String() != path {
		t.Fatal("remote paste read a local image")
	}
}
