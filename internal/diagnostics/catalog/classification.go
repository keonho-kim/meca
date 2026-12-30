// Purpose: Bind shared sentinel templates to stable product failure classes.
// Pattern: Declarative error classification.
// Usage: Fault constructors retain these semantics through wrapping and joining.
// Related: internal/diagnostics/catalog/messages.go, internal/diagnostics/fault/error.go.
package catalog

func MessageCode(message Message) string {
	switch message {
	case DesktopVMIntegrity:
		return VMIntegrityFailed
	case BrowserInput:
		return InvalidArgument
	case BrowserScope, BrowserImage, BrowserClosed, BrowserResult, BrowserStale:
		return FailedPrecondition
	case BrowserLimit:
		return ResourceExhausted
	case BrowserIntegrity, BrowserArchive:
		return IntegrityFailed
	case BrowserUnsupported, BrowserRuntime, BrowserLibraryMissing, BrowserProcessFailed:
		return Unavailable

	case SkillsInvalidSkillRequest, SessionInvalidOrExpiredSessionPageCursorRefresh, TeamWorkReferenceMustIdentifyPublicProposal:
		return InvalidArgument
	case SkillsSkillNotFound, ServerHistoryRecordWasNotFound, SessionSessionWasNotFound, ServerRequestWasNotFound:
		return NotFound
	case SkillsSkillReadLimitExceeded, HistoryStoredOriginalExceedsTheReadBudgetNarrow, AdmissionServerWorkExceedsItsAdmissionBudget, CapacityStorageCapacityLimitReachedExistingRecordsAnd, SessionSessionListSnapshotLimitReachedRefreshRetry:
		return ResourceExhausted
	case SkillsSkillRequiresAnExplicitUserMention:
		return FailedPrecondition
	case RunRuntimeObservationCouldNotBeCommittedOr:
		return PersistenceFailed
	case CredentialstoreCredentialAuthenticationFailedExistingDataWasPreserved, SessionSessionDoesNotBelongToThisDatabase:
		return IntegrityFailed
	case LocalKeysPrivateDirectory, LocalKeysPrivateFile, LocalKeysUnsupportedStore:
		return FailedPrecondition
	case LocalKeysInvalidKey, LocalKeysConflict, LocalKeysVerificationFailed:
		return IntegrityFailed
	default:
		return ""
	}
}
