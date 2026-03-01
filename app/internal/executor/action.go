package executor

import (
	"context"
	"encoding/json"
)

// NativeAction is the interface that all Go-native action implementations must satisfy.
// Native actions bypass the Java bridge entirely — they execute in-process.
//
// Execute receives:
//   - ctx: standard Go context (carries deadline/cancellation)
//   - config: the token-resolved JSON config of the action node (all #token# already substituted)
//   - execCtx: the mutable execution context map
//
// Returns:
//   - output: the action's result value (stored under actionName in the context by the chain walker)
//   - err: nil on success, or a domain signal type (ReturnSignal, GoToSignal, etc.), or an error
type NativeAction interface {
	Execute(ctx context.Context, config json.RawMessage, execCtx ExecutionContext) (any, error)
}

// NativeActionFunc is a convenience adapter that allows ordinary functions to be
// used as NativeAction implementations.
type NativeActionFunc func(ctx context.Context, config json.RawMessage, execCtx ExecutionContext) (any, error)

// Execute calls f(ctx, config, execCtx).
func (f NativeActionFunc) Execute(ctx context.Context, config json.RawMessage, execCtx ExecutionContext) (any, error) {
	return f(ctx, config, execCtx)
}

// ChainWalker is an interface that complex native actions (ForAction, ForMapAction,
// TryCatchAction) use to walk sub-chains (alternativeAction branches). The chain
// runner implements this interface and injects it into actions that need it.
type ChainWalker interface {
	// WalkSubChain executes the given action sub-chain in the provided context.
	// It returns the last output value and any flow-control signal.
	WalkSubChain(ctx context.Context, execCtx ExecutionContext, first *ActionNode, opts RunOptions) (any, error)
}

// ChainWalkerAware is an optional interface that native actions can implement to
// receive a reference to the chain walker before execution. This is used by loop
// and try-catch actions that need to walk sub-chains.
type ChainWalkerAware interface {
	SetChainWalker(walker ChainWalker)
}
