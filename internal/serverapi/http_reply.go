// Purpose: Negotiate JSON or binary Protobuf for native replies and hold output memory until network delivery finishes.
// Pattern: HTTP response boundary with byte admission and pooled compression.
// Usage: Command, task control and attachment errors share this writer.
// Related: internal/serverapi/transport.go, internal/serverapi/http_compression.go.
package serverapi

import (
	"mime"
	"net/http"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	diagcatalog "github.com/keonho-kim/meca/internal/diagnostics/catalog"
	faults "github.com/keonho-kim/meca/internal/diagnostics/fault"
	"github.com/keonho-kim/meca/internal/serverapi/admission"
	v1 "github.com/keonho-kim/meca/internal/serverapi/gen/mecav1"
)

const binaryMedia = "application/protobuf"

func requestDecoder(r *http.Request) func([]byte, proto.Message) error {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err == nil {
		switch media {
		case "application/json":
			return protojson.Unmarshal
		case binaryMedia:
			return proto.UnmarshalOptions{DiscardUnknown: true}.Unmarshal
		}
	}
	return nil
}

func replyEncoder(w http.ResponseWriter, r *http.Request) (func(proto.Message) ([]byte, error), int64) {
	w.Header().Add("Vary", "Accept")
	if r.Header.Get("Accept") == binaryMedia {
		w.Header().Set("Content-Type", binaryMedia)
		return proto.Marshal, 1
	}
	w.Header().Set("Content-Type", "application/json")
	return protojson.Marshal, 6
}

func (t *Transport) writeControlReply(w http.ResponseWriter, r *http.Request, reply *v1.Reply) {
	t.outputOnce.Do(func() {
		if t.outputs == nil {
			t.outputs = admission.New(32 << 20)
		}
	})
	// Six bytes cover JSON escaping per UTF-8 byte; fixed slack covers this schema's field names.
	encode, factor := replyEncoder(w, r)
	release, ok := t.outputs.Try(int64(proto.Size(reply))*factor + 64<<10)
	if !ok {
		reply = t.api.errorReply(reply.GetId(), faults.New(diagcatalog.ResourceExhausted, diagcatalog.PayloadMemoryLimit))
	} else {
		defer release()
	}
	body, err := encode(reply)
	if err != nil {
		http.Error(w, diagcatalog.Text(diagcatalog.ServerapiCouldNotEncodeReply), http.StatusInternalServerError)
		return
	}
	status := 0
	if reply.GetError() != nil {
		status = diagcatalog.HTTPStatus(reply.GetError().Code)
	}
	reply = nil
	writeReplyBody(w, r, body, status)
}
