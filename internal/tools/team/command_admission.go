// Purpose: Bind shared mutation reservations to the queued command's actual owned lifetime.
// Pattern: Process admission callback with effect-boundary checks.
// Usage: Executor.Prepare installs this callback on one concrete local shell operation.
// Related: internal/tools/team/executor.go, internal/tools/team/admission.go, internal/tools/local/command_operation.go.
package team

import "context"

func (e *Executor) checkCommandOutputs(outputs []string) error {
	if len(outputs) == 0 {
		return nil
	}
	targets, err := e.canonicalPaths(outputs, false)
	if err != nil {
		return err
	}
	return e.Peer.CheckWork(targets)
}

func (op *localOperation) admitCommand(ctx context.Context) (func(), error) {
	e := op.executor
	meta := op.operation.Preparation()
	leasePaths := op.paths
	if meta.UnresolvedWrite {
		leasePaths = []string{e.Project}
	}
	held, err := e.reservePaths(ctx, op.call, leasePaths, true)
	if err != nil {
		return nil, err
	}
	if err := e.Peer.CheckUserDecision(); err != nil {
		return held.Release, err
	}
	if err := e.checkCommandOutputs(meta.Paths); err != nil {
		return held.Release, err
	}
	if err := e.Peer.CheckWork(op.paths); err != nil {
		return held.Release, err
	}
	if !meta.UnresolvedWrite {
		return held.Release, nil
	}
	// A dynamic write has no narrower trustworthy boundary. Hold a transient
	// project reservation without changing the peer's declared contribution.
	if err := e.Peer.BeginWrite(e.Project); err != nil {
		return held.Release, err
	}
	return func() { e.Peer.EndWrite(e.Project); held.Release() }, nil
}
