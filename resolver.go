package cdlscope

import (
	"fmt"
	"strings"
)

// Assignment is the result of resolving one shot. A CDL can have several
// scopes; ScopeIndex identifies the exact scope that selected it.
type Assignment struct {
	ShotID     string `json:"shotId"`
	CDLID      string `json:"cdlId"`
	ScopeIndex int    `json:"scopeIndex"`
	Scope      Scope  `json:"scope"`
	CDL        CDL    `json:"cdl"`
}

// Unmatched records why a shot was deliberately left without a grade.
type Unmatched struct {
	ShotID string `json:"shotId"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// Plan contains one assignment per safely matched shot. Unmatched shots are
// never assigned a fallback CDL.
type Plan struct {
	Assignments []Assignment `json:"assignments"`
	Unmatched   []Unmatched  `json:"unmatched"`
}

// Resolver holds a validated CDL set and resolves shots against it.
type Resolver struct {
	cdls []CDL
}

// NewResolver validates every scope before any shot is processed.
func NewResolver(cdls []CDL) (*Resolver, error) {
	seen := make(map[string]struct{}, len(cdls))
	copied := make([]CDL, len(cdls))
	for i, cdl := range cdls {
		if cdl.ID == "" {
			return nil, fmt.Errorf("CDL at index %d has an empty ID", i)
		}
		if _, exists := seen[cdl.ID]; exists {
			return nil, fmt.Errorf("duplicate CDL ID %q", cdl.ID)
		}
		seen[cdl.ID] = struct{}{}
		if len(cdl.Scopes) == 0 {
			return nil, fmt.Errorf("CDL %q has no scopes", cdl.ID)
		}
		for scopeIndex, scope := range cdl.Scopes {
			if err := scope.Validate(); err != nil {
				return nil, fmt.Errorf("CDL %q scopes[%d]: %w", cdl.ID, scopeIndex, err)
			}
		}
		copied[i] = cloneCDL(cdl)
	}
	return &Resolver{cdls: copied}, nil
}

// Resolve finds the most specific scope for a shot. Every supplied scope field
// must match. A missing shot source ID is an immediate error, even if the CDL
// set contains a broad or global-looking grade.
func (r *Resolver) Resolve(shot Shot) (Assignment, error) {
	if err := shot.validate(); err != nil {
		return Assignment{}, err
	}
	if strings.TrimSpace(shot.SourceID) == "" {
		return Assignment{}, fmt.Errorf("%w: shot %q", ErrMissingSourceID, shot.ID)
	}

	var best *Assignment
	bestScore := -1
	var tied []Assignment
	for _, cdl := range r.cdls {
		for scopeIndex, scope := range cdl.Scopes {
			score := matchScope(shot, scope)
			if score < 0 {
				continue
			}
			candidate := Assignment{
				ShotID:     shot.ID,
				CDLID:      cdl.ID,
				ScopeIndex: scopeIndex,
				Scope:      cloneScope(scope),
				CDL:        cloneCDL(cdl),
			}
			switch {
			case score > bestScore:
				bestScore = score
				best = &candidate
				tied = tied[:0]
			case score == bestScore:
				if best == nil || candidate.CDLID != best.CDLID {
					tied = append(tied, candidate)
				}
			}
		}
	}

	if best == nil {
		return Assignment{}, fmt.Errorf("%w: shot %q", ErrNoMatch, shot.ID)
	}
	if len(tied) > 0 {
		ids := make([]string, 0, len(tied)+1)
		ids = append(ids, best.CDLID)
		for _, candidate := range tied {
			ids = append(ids, candidate.CDLID)
		}
		return Assignment{}, fmt.Errorf("%w: shot %q candidates %s",
			ErrAmbiguousMatch, shot.ID, strings.Join(ids, ", "))
	}
	return *best, nil
}

// Plan resolves all shots and preserves input order. It never stops at the
// first unmatched shot and never falls back to a global CDL.
func (r *Resolver) Plan(shots []Shot) Plan {
	plan := Plan{
		Assignments: make([]Assignment, 0, len(shots)),
		Unmatched:   make([]Unmatched, 0),
	}
	for _, shot := range shots {
		assignment, err := r.Resolve(shot)
		if err == nil {
			plan.Assignments = append(plan.Assignments, assignment)
			continue
		}
		plan.Unmatched = append(plan.Unmatched, Unmatched{
			ShotID: shot.ID,
			Code:   errorCode(err),
			Reason: err.Error(),
		})
	}
	return plan
}

// Resolve resolves a single shot against a CDL set.
func Resolve(shot Shot, cdls []CDL) (Assignment, error) {
	resolver, err := NewResolver(cdls)
	if err != nil {
		return Assignment{}, err
	}
	return resolver.Resolve(shot)
}

// ResolvePlan resolves a complete editorial assembly against a CDL set.
func ResolvePlan(shots []Shot, cdls []CDL) (Plan, error) {
	resolver, err := NewResolver(cdls)
	if err != nil {
		return Plan{}, err
	}
	return resolver.Plan(shots), nil
}
