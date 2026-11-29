package cdlscope

import "errors"

var (
	// ErrMissingSourceID rejects a shot whose source ID was not supplied.
	// Such a shot must remain unassigned rather than inherit a global grade.
	ErrMissingSourceID = errors.New("shot is missing source ID")

	// ErrScopeMissingSourceID rejects a CDL scope without an explicit source.
	ErrScopeMissingSourceID = errors.New("CDL scope is missing source ID")

	// ErrScopeNotSpecific rejects source-only scopes that could bleed across
	// scenes or shots.
	ErrScopeNotSpecific = errors.New("CDL scope needs scene, shot, or frame range")

	ErrNoMatch        = errors.New("no CDL scope matches shot")
	ErrAmbiguousMatch = errors.New("multiple CDL scopes match shot with equal specificity")
	ErrInvalidShot    = errors.New("invalid shot metadata")
)
