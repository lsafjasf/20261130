package conform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrBatchNotUnique blocks publication when any render is unmatched or
// conflicted.
var ErrBatchNotUnique = errors.New("batch contains renders that are not uniquely matched")

// ErrDestinationExists reports a no-overwrite violation.
var ErrDestinationExists = errors.New("destination already exists")

// ApplySummary reports successful no-overwrite operations.
type ApplySummary struct {
	Copied  int `json:"copied"`
	Skipped int `json:"skipped"`
}

// Apply publishes all planned actions after a full fail-closed preflight.
// It re-verifies source-media identities so a changed source cannot be
// published under a stale identity.
func Apply(ctx context.Context, report *Report) (ApplySummary, error) {
	if report == nil {
		return ApplySummary{}, errors.New("report is nil")
	}
	if !report.OK {
		return ApplySummary{}, ErrBatchNotUnique
	}
	if ctx == nil {
		ctx = context.Background()
	}

	destinations := make(map[string]int, len(report.Actions))
	copies := make([]Action, 0, len(report.Actions))
	var summary ApplySummary

	for _, action := range report.Actions {
		if action.RenderIndex < 0 || action.RenderIndex >= len(report.Renders) {
			return ApplySummary{}, fmt.Errorf("action has invalid render index %d", action.RenderIndex)
		}
		if previous, exists := destinations[action.Destination]; exists {
			return ApplySummary{}, fmt.Errorf(
				"renders #%d and #%d share destination %s",
				previous, action.RenderIndex, action.Destination,
			)
		}
		destinations[action.Destination] = action.RenderIndex

		render := report.Renders[action.RenderIndex]
		if err := verifySourceIdentity(render); err != nil {
			return ApplySummary{}, err
		}
		info, err := os.Stat(action.Source)
		if err != nil {
			return ApplySummary{}, fmt.Errorf("render #%d source: %w", action.RenderIndex, err)
		}
		if !info.Mode().IsRegular() {
			return ApplySummary{}, fmt.Errorf("render #%d source is not a regular file", action.RenderIndex)
		}

		existing, err := os.Lstat(action.Destination)
		if errors.Is(err, os.ErrNotExist) {
			copies = append(copies, action)
			continue
		}
		if err != nil {
			return ApplySummary{}, fmt.Errorf("render #%d destination: %w", action.RenderIndex, err)
		}
		if !existing.Mode().IsRegular() {
			return ApplySummary{}, fmt.Errorf(
				"render #%d destination exists and is not a regular file: %s",
				action.RenderIndex, action.Destination,
			)
		}
		same, err := sameFileContents(action.Source, action.Destination)
		if err != nil {
			return ApplySummary{}, fmt.Errorf("render #%d existing destination: %w", action.RenderIndex, err)
		}
		if !same {
			return ApplySummary{}, fmt.Errorf(
				"render #%d: %w: %s",
				action.RenderIndex, ErrDestinationExists, action.Destination,
			)
		}
		summary.Skipped++
	}

	for _, action := range copies {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		render := report.Renders[action.RenderIndex]
		if err := verifySourceIdentity(render); err != nil {
			return summary, err
		}
		if err := copyNoReplace(ctx, action.Source, action.Destination); err != nil {
			return summary, fmt.Errorf("render #%d: %w", action.RenderIndex, err)
		}
		summary.Copied++
	}
	return summary, nil
}

func verifySourceIdentity(render RenderResult) error {
	if render.SourceMedia == "" || render.SourceSHA256 == "" {
		return nil
	}
	observed, err := HashFile(render.SourceMedia)
	if err != nil {
		return fmt.Errorf("render #%d source media changed or became unreadable: %w", render.Index, err)
	}
	if observed != render.SourceSHA256 {
		return fmt.Errorf(
			"render #%d source media no longer matches identity %s",
			render.Index, render.IdentityID,
		)
	}
	return nil
}

func sameFileContents(left, right string) (bool, error) {
	leftHash, err := HashFile(left)
	if err != nil {
		return false, err
	}
	rightHash, err := HashFile(right)
	if err != nil {
		return false, err
	}
	return leftHash == rightHash, nil
}

func copyNoReplace(ctx context.Context, source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()

	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("source is not a regular file")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return fmt.Errorf("create destination directory: %w", err)
	}

	temp, err := os.CreateTemp(filepath.Dir(destination), ".shotconform-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	ok := false
	defer func() {
		if !ok {
			temp.Close()
		}
	}()
	if err := temp.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if _, err := io.Copy(temp, contextReader{ctx: ctx, reader: input}); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	ok = true

	if err := os.Link(tempName, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%w: %s", ErrDestinationExists, destination)
		}
		return err
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (reader contextReader) Read(buffer []byte) (int, error) {
	if err := reader.ctx.Err(); err != nil {
		return 0, err
	}
	return reader.reader.Read(buffer)
}
