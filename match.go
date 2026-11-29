package cdlscope

import (
	"errors"
)

func matchScope(shot Shot, scope Scope) int {
	if scope.SourceID == "" {
		return -1
	}
	if shot.SourceID == "" {
		return -1
	}
	if scope.SourceID != shot.SourceID {
		return -1
	}

	score := 10
	if scope.Scene != "" {
		if shot.Scene == "" || scope.Scene != shot.Scene {
			return -1
		}
		score += 5
	}
	if scope.Shot != "" {
		if shot.ShotCode == "" || scope.Shot != shot.ShotCode {
			return -1
		}
		score += 4
	}
	if scope.CameraID != "" {
		if shot.CameraID == "" || scope.CameraID != shot.CameraID {
			return -1
		}
		score += 2
	}
	if scope.Reel != "" {
		if shot.Reel == "" || scope.Reel != shot.Reel {
			return -1
		}
		score++
	}
	if len(scope.Frames) > 0 {
		if !framesMatch(scope.Frames, shot) {
			return -1
		}
		score += 3
	}
	return score
}

func framesMatch(scopeFrames []FrameRange, shot Shot) bool {
	if shot.ReferenceFrame != nil {
		for _, frames := range scopeFrames {
			if frames.contains(*shot.ReferenceFrame) {
				return true
			}
		}
	}
	for _, shotFrames := range shot.Frames {
		for _, scoped := range scopeFrames {
			if scoped.overlaps(shotFrames) {
				return true
			}
		}
	}
	return false
}

func cloneCDL(cdl CDL) CDL {
	clone := cdl
	clone.Scopes = make([]Scope, len(cdl.Scopes))
	for i, scope := range cdl.Scopes {
		clone.Scopes[i] = cloneScope(scope)
	}
	return clone
}

func cloneScope(scope Scope) Scope {
	clone := scope
	clone.Frames = append([]FrameRange(nil), scope.Frames...)
	return clone
}

func errorCode(err error) string {
	switch {
	case errors.Is(err, ErrMissingSourceID):
		return "missing_source_id"
	case errors.Is(err, ErrNoMatch):
		return "no_match"
	case errors.Is(err, ErrAmbiguousMatch):
		return "ambiguous_match"
	case errors.Is(err, ErrInvalidShot):
		return "invalid_shot"
	default:
		return "resolve_error"
	}
}
