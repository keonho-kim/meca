// Purpose: Declare tokenizer and opt-in model evaluation failures without exposing input or credentials.
// Pattern: Diagnostic message catalog.
// Usage: The LM Studio text-token adapter returns these static errors to its optional caller.
// Related: internal/provider/httpclient/text_tokens.go, scripts/contexteval/main.go.
package catalog

const (
	TextTokensUnavailable   Message = "model text tokenization is unavailable"
	TextTokensInvalidReply  Message = "model text tokenizer returned an invalid response"
	ContextEvalRepetitions  Message = "repeats must be between 1 and 10"
	ContextEvalRoundTrip    Message = "%s: round-trip mismatch"
	ContextEvalTokenizer    Message = "tokenizer %s: %w"
	ContextEvalFailed       Message = "evaluation contains failures; inspect %s"
	ContextEvalCall         Message = "unsupported evaluation call %s"
	ContextEvalMissingUsage Message = "missing provider usage for model call %d"
	ContextEvalUnknownCase  Message = "unknown evaluation case %q"
)
