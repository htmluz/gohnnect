package executor

import (
	"sync"
)

// CancelRegistry tracks in-flight executions by their monitoring process ID.
// Callers can cancel a running chain by calling Cancel with the process ID;
// the chain walker polls IsCancelled on each action boundary.
type CancelRegistry struct {
	mu      sync.RWMutex
	cancels map[string]context_cancel
}

// context_cancel holds the cancel function for a single in-flight execution.
type context_cancel struct {
	cancelFn func()
}

// NewCancelRegistry creates an empty CancelRegistry.
func NewCancelRegistry() *CancelRegistry {
	return &CancelRegistry{
		cancels: make(map[string]context_cancel),
	}
}

// Register records the cancel function for a running execution.
// Must be called before the chain walk begins.
func (r *CancelRegistry) Register(processID string, cancelFn func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancels[processID] = context_cancel{cancelFn: cancelFn}
}

// Deregister removes the entry for a completed execution.
// Must be called (deferred) when the chain walk finishes.
func (r *CancelRegistry) Deregister(processID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.cancels, processID)
}

// Cancel triggers cancellation for the given execution.
// Returns true if the execution was found and cancelled, false if not found.
func (r *CancelRegistry) Cancel(processID string) bool {
	r.mu.RLock()
	cc, ok := r.cancels[processID]
	r.mu.RUnlock()
	if !ok {
		return false
	}
	cc.cancelFn()
	return true
}

// IsRegistered returns whether the given execution is currently in-flight.
func (r *CancelRegistry) IsRegistered(processID string) bool {
	r.mu.RLock()
	_, ok := r.cancels[processID]
	r.mu.RUnlock()
	return ok
}
