// Purpose: Verify request admission, input deadlines and capacity limits.
// Pattern: Feature-level behavior tests.
// Usage: go test ./internal/serverapi.
// Related: internal/serverapi/transport.go, internal/serverapi/admission/input.go, internal/serverapi/http.go.
package serverapi

import (
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/keonho-kim/meca/internal/agent/model"
	"github.com/keonho-kim/meca/internal/agent/modeltest"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

type eofNoticeBody struct {
	io.Reader
	read chan struct{}
	once sync.Once
}

func (b *eofNoticeBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF {
		b.once.Do(func() { close(b.read) })
	}
	return n, err
}
func (*eofNoticeBody) Close() error { return nil }

func TestChunkedControlAdmission(t *testing.T) {
	f := newFixture(t, idleGenerator)
	transport := nativeTransport(t, f, "sse")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	release, err := f.api.readLimit().Acquire(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	body := &eofNoticeBody{Reader: strings.NewReader(`{"id":"first","listSkills":{}}`), read: make(chan struct{})}
	first := httptest.NewRequestWithContext(ctx, "POST", "http://localhost:8787/v1/command", body)
	first.ContentLength = -1
	first.Header.Set("Authorization", "Bearer "+testToken)
	first.Header.Set("Content-Type", "application/json")
	done := make(chan struct{})
	go func() { defer close(done); transport.ServeHTTP(httptest.NewRecorder(), first) }()
	defer func() { cancel(); <-done }()
	<-body.read
	second := httptest.NewRequestWithContext(ctx, "POST", "http://localhost:8787/v1/command", strings.NewReader(`{"id":"second","state":{}}`))
	second.ContentLength = -1
	second.Header = first.Header.Clone()
	writer := httptest.NewRecorder()
	transport.ServeHTTP(writer, second)
	if writer.Code != 200 {
		t.Fatalf("independent control: %d %s", writer.Code, writer.Body)
	}
}

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	read      time.Time
	set       bool
	cancel    context.CancelFunc
	flushRead time.Time
}

func (w *deadlineRecorder) SetReadDeadline(value time.Time) error {
	w.read = value
	w.set = w.set || !value.IsZero()
	return nil
}
func (w *deadlineRecorder) FlushError() error {
	w.flushRead = w.read
	if w.cancel != nil {
		w.cancel()
	}
	return nil
}

func TestStreamingInputDeadline(t *testing.T) {
	f := newFixture(t, idleGenerator)
	transport := nativeTransport(t, f, "sse")
	post := httptest.NewRequest("POST", "http://localhost:8787/v1/command", strings.NewReader(`{"state":{}}`))
	post.Header.Set("Authorization", "Bearer "+testToken)
	post.Header.Set("Content-Type", "application/json")
	writer := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	transport.ServeHTTP(writer, post)
	if !writer.set || !writer.read.IsZero() || !writer.flushRead.IsZero() || writer.Code != 200 {
		t.Fatal(writer.set, writer.read, writer.Code)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	get := httptest.NewRequestWithContext(ctx, "GET", "http://localhost:8787/v1/events", nil)
	get.Header.Set("Authorization", "Bearer "+testToken)
	writer = &deadlineRecorder{ResponseRecorder: httptest.NewRecorder(), cancel: cancel}
	transport.ServeHTTP(writer, get)
	if writer.set {
		t.Fatal("idle GET stream received an input deadline")
	}
}

func TestReservedControlAndReadAdmission(t *testing.T) {
	f := newFixture(t, modeltest.Generator(func(ctx context.Context, _ model.Request, _ func(model.Event) error) error {
		<-ctx.Done()
		return ctx.Err()
	}))
	transport := nativeTransport(t, f, "sse")
	task, cursor := startNativeTask(t, f, "reserved-control", "hold")
	for range maxRequests {
		transport.requests <- struct{}{}
	}
	response := nativeRequest(t, transport, "POST", "/v1/tasks/"+task.ID+"/cancel", "")
	if response.Code != 200 {
		t.Fatal("control shared ordinary request capacity", response.Code, response.Body.String())
	}
	for range maxRequests {
		<-transport.requests
	}
	waitNativeTask(t, deadline(t), f.app, task.ID, cursor)
	release, ok := f.api.readLimit().Try(readCapacity)
	if !ok {
		t.Fatal("read capacity unexpectedly busy")
	}
	defer release()
	reply := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_History{History: &v1.HistoryRequest{SessionId: task.Session}}})
	if reply.GetError().GetCode() != "resource_exhausted" {
		t.Fatal("expensive read waited instead of rejecting", reply)
	}
	resources := nativeCommand(t, transport, &v1.Command{Operation: &v1.Command_Resources{Resources: &v1.Empty{}}})
	if resources.GetResources().GetResidentBytes() == 0 && resources.GetResources().GetErrorCode() == "" {
		t.Fatal(resources)
	}
}

func TestInputBudgetRejectsBeforeTaskAdmission(t *testing.T) {
	f := newFixture(t, idleGenerator)
	transport := nativeTransport(t, f, "sse")
	release, ok := transport.inputs.Try(32 << 20)
	if !ok {
		t.Fatal("cannot occupy control budget")
	}
	defer release()
	reply := nativeRequest(t, transport, "POST", "/v1/command", `{"selectSession":{"create":true}}`)
	if reply.Code != 429 || f.app.State().Session.ID != "" {
		t.Fatal("control exceeded input admission", reply.Code, reply.Body.String())
	}
}
