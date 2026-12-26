// Purpose: Normalize registered tool and transport identities into shared failure classes.
// Pattern: Declarative error taxonomy.
// Usage: Central classification and persisted event validation reject arbitrary product codes.
// Related: internal/diagnostics/catalog/codes.go, internal/diagnostics/fault/tool.go.
package catalog

// IsCoordination identifies rejected effects which require a current decision.
func IsCoordination(code string) bool {
	switch code {
	case TeamWorkConflict, StaleTarget, InstructionChanged, TeamFeedbackPending, TeamCommandPending:
		return true
	}
	return false
}

func Semantic(code string) string {
	switch code {
	case StorageBusy:
		return Unavailable
	case StorageReadOnly:
		return FailedPrecondition
	case StorageFull:
		return ResourceExhausted
	case StorageCorrupt:
		return IntegrityFailed
	case StorageIO:
		return PersistenceFailed
	case AccessRejectedCode:
		return PermissionDenied
	case InvalidCommand:
		return InvalidArgument
	case StaleTarget, InstructionChanged, AmbiguousText, TextNotFound, TeamWorkConflict:
		return Conflict
	case Timeout:
		return DeadlineExceeded
	case Interrupted:
		return Canceled
	case ProcessFailed, ExecutionFailed, BatchNotExecuted, LogWriteFailed:
		return OperationFailed
	case PathNotFound:
		return NotFound
	case TeamCommandPending, TeamFeedbackPending, SessionClosed:
		return FailedPrecondition
	case OutputTruncated, DiagnosticRecordLimitCode:
		return ResourceExhausted
	case RotationDeferredCode:
		return Unavailable
	case HttpHandlerPanic, HttpServerError, TlsHandshakeFailed:
		return Internal
	default:
		return code
	}
}

func ValidCode(code string) bool { return code == "" || Priority(Semantic(code)) > 0 }
