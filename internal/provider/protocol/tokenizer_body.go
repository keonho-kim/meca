// Purpose: Reuse per-message wire fragments for exact chat tokenization without a full body copy.
// Pattern: Replayable segmented request value.
// Usage: vLLM preflight reads TokenizerBody before the same messages enter Encoder.Encode.
// Related: internal/provider/protocol/body.go, internal/provider/httpclient/context.go.
package protocol

func TokenizerBody(messages []Message, header any) (Body, error) {
	encoded, err := wireJSON.Marshal(header)
	if err != nil {
		return Body{}, err
	}
	array, prefix, messages := (requestHeader{controls: encoded}).startHistory(`,"messages":[`, messages)
	for _, data := range prefix {
		array.add(data)
	}
	for i := range messages {
		content := messages[i].encoded
		if content == nil {
			content, err = wireJSON.Marshal(messages[i])
			if err != nil {
				return Body{}, err
			}
			messages[i].encoded = content
		}
		array.add(content)
	}
	return array.finish(), nil
}
