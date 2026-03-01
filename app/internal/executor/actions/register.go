// Package actions contains all Go-native action implementations for the executor.
// Each action implements the executor.NativeAction interface.
//
// Actions are grouped by category and registered via RegisterAll() (stateless actions)
// and RegisterWithDeps() (actions that need database/crypto access).
package actions

import (
	"gohnnect.internal/gohnnect/internal/executor"
)

// ActionPrefix is the common Java package prefix for all actions.
const ActionPrefix = "br.com.senior.plutaoapp.workflow.actions."

// RegisterAll registers all stateless native Go action implementations.
// These actions don't need repository or crypto access.
func RegisterAll(r *executor.ActionRegistry) {
	registerFlowControl(r)
	registerStringOps(r)
	registerCollections(r)
	registerDateTime(r)
	registerDataConversion(r)
	registerMonitoringMisc(r)
}

// RegisterWithDeps registers actions that require external dependencies
// (repositories, crypto password, etc.). Call this after RegisterAll().
func RegisterWithDeps(r *executor.ActionRegistry, deps *Deps) {
	if deps == nil {
		return
	}
	if deps.ParameterRepo != nil {
		registerParameter(r, deps)
	}
	if deps.SequenceRepo != nil {
		registerSequence(r, deps)
	}
	if deps.FromToRepo != nil {
		registerFromTo(r, deps)
	}
	// HTTP actions: some need CredentialRepo, but GetImageFromUrl and HeaderOasisSoap don't.
	// Register them all — actions that need credentials will fail gracefully if repo is nil.
	registerHTTP(r, deps)
	// Database actions: register if DBConnector is configured.
	if deps.DBConnector != nil {
		registerDatabase(r, deps)
	}
}
