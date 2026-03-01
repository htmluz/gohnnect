package executor

import (
	"sort"
	"sync"
)

// ActionRegistry maps fully-qualified action type strings (e.g.
// "br.com.senior.plutaoapp.workflow.actions.StringReplaceAction") to their
// native Go implementations. Actions not found in the registry fall through to
// the Java bridge.
//
// The registry is safe for concurrent reads after initial registration. It should
// be populated at startup before any chain execution begins.
type ActionRegistry struct {
	mu      sync.RWMutex
	actions map[string]NativeAction
}

// NewActionRegistry creates an empty registry.
func NewActionRegistry() *ActionRegistry {
	return &ActionRegistry{
		actions: make(map[string]NativeAction),
	}
}

// Register adds a native action under the given fully-qualified actionType key.
// If an action is already registered under that key, it is replaced.
func (r *ActionRegistry) Register(actionType string, action NativeAction) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions[actionType] = action
}

// RegisterFunc is a convenience method that registers a NativeActionFunc.
func (r *ActionRegistry) RegisterFunc(actionType string, fn NativeActionFunc) {
	r.Register(actionType, fn)
}

// Lookup returns the native action for actionType, or nil if not registered.
func (r *ActionRegistry) Lookup(actionType string) NativeAction {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.actions[actionType]
}

// Len returns the number of registered native actions.
func (r *ActionRegistry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.actions)
}

// Keys returns a sorted list of all registered action type strings.
func (r *ActionRegistry) Keys() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	keys := make([]string, 0, len(r.actions))
	for k := range r.actions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
