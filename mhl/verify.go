package mhl

import (
	"context"
	"sort"
)

// VerifyOptions controls manifest loading and copy verification.
type VerifyOptions struct {
	Workers              int
	AdditionalAlgorithms []string
	ExcludePaths         []string
	NoFollowReferences   bool
}

// Verify loads a manifest (or manifest directory) and compares it with a
// copied tree. Referenced manifests are followed by default.
func Verify(ctx context.Context, manifestSource, copyRoot string) (*Report, error) {
	return VerifyWithOptions(ctx, manifestSource, copyRoot, VerifyOptions{})
}

// VerifyWithOptions is Verify with explicit options.
func VerifyWithOptions(
	ctx context.Context,
	manifestSource string,
	copyRoot string,
	opts VerifyOptions,
) (*Report, error) {
	if _, err := normalizeAlgorithms(opts.AdditionalAlgorithms); err != nil {
		return nil, err
	}
	chain, err := LoadChainWithOptions(ctx, manifestSource, LoadOptions{
		FollowReferences: !opts.NoFollowReferences,
	})
	if err != nil {
		return nil, err
	}

	index := buildExpectedIndex(chain.Manifests)
	excluded := append([]string(nil), opts.ExcludePaths...)
	excluded = append(excluded, manifestExclusions(copyRoot, chain.Manifests)...)
	scan, err := ScanTree(ctx, copyRoot, ScanOptions{
		Algorithms:   algorithmsFor(index, opts.AdditionalAlgorithms),
		Workers:      opts.Workers,
		ExcludePaths: excluded,
	})
	if err != nil {
		return nil, err
	}

	actualByPath := make(map[string]FileRecord, len(scan.Files))
	actualPaths := make([]string, 0, len(scan.Files))
	for _, file := range scan.Files {
		actualByPath[file.RelativePath] = file
		actualPaths = append(actualPaths, file.RelativePath)
	}
	sort.Strings(actualPaths)

	report := &Report{
		Manifest: ManifestSummary{
			Files:          manifestSources(chain.Manifests),
			RawEntries:     index.rawEntries,
			UniquePaths:    len(index.paths),
			RawLinks:       index.rawLinks,
			UniqueLinks:    len(chain.Links),
			DuplicateLinks: max(0, index.rawLinks-len(chain.Links)),
		},
		Copy: CopySummary{
			Root:      copyRoot,
			FileCount: len(scan.Files),
		},
		Missing:        []Finding{},
		Extra:          []Finding{},
		Changed:        []Finding{},
		Unverified:     []Finding{},
		Unreadable:     []Finding{},
		CaseCollisions: caseCollisions(index, scan.Files),
		Chain:          append([]TransferRecord(nil), chain.Links...),
		Warnings:       append([]string(nil), chain.Warnings...),
		ScanIssues:     append([]ScanIssue(nil), scan.Issues...),
	}
	if report.Chain == nil {
		report.Chain = []TransferRecord{}
	}
	if report.CaseCollisions == nil {
		report.CaseCollisions = []CaseCollision{}
	}

	verified := 0
	for _, relativePath := range index.paths {
		records := index.byPath[relativePath]
		actual, exists := actualByPath[relativePath]
		if !exists {
			report.Missing = append(report.Missing, Finding{
				RelativePath: relativePath,
				Expected:     expectedSnapshots(records),
				CaseAliases:  caseAliases(relativePath, actualPaths),
			})
			continue
		}

		if actual.Error != "" {
			actualSnapshot := snapshotFromActual(actual)
			report.Unreadable = append(report.Unreadable, Finding{
				RelativePath: relativePath,
				Expected:     expectedSnapshots(records),
				Actual:       &actualSnapshot,
				Reasons:      []string{actual.Error},
			})
			continue
		}

		status, reasons := bestComparison(records, actual)
		switch status {
		case matchVerified:
			verified++
		case matchUnverified:
			actualSnapshot := snapshotFromActual(actual)
			report.Unverified = append(report.Unverified, Finding{
				RelativePath: relativePath,
				Expected:     expectedSnapshots(records),
				Actual:       &actualSnapshot,
				Reasons:      reasons,
			})
		default:
			actualSnapshot := snapshotFromActual(actual)
			report.Changed = append(report.Changed, Finding{
				RelativePath: relativePath,
				Expected:     expectedSnapshots(records),
				Actual:       &actualSnapshot,
				Reasons:      reasons,
			})
		}
	}

	for _, relativePath := range actualPaths {
		if _, expected := index.byPath[relativePath]; expected {
			continue
		}
		actual := actualByPath[relativePath]
		actualSnapshot := snapshotFromActual(actual)
		report.Extra = append(report.Extra, Finding{
			RelativePath: relativePath,
			Actual:       &actualSnapshot,
			CaseAliases:  caseAliases(relativePath, index.paths),
		})
	}

	sortFindings(report.Missing)
	sortFindings(report.Extra)
	sortFindings(report.Changed)
	sortFindings(report.Unverified)
	sortFindings(report.Unreadable)
	report.Summary = Summary{
		Verified:       verified,
		Missing:        len(report.Missing),
		Extra:          len(report.Extra),
		Changed:        len(report.Changed),
		Unverified:     len(report.Unverified),
		Unreadable:     len(report.Unreadable),
		ScanIssues:     len(report.ScanIssues),
		CaseCollisions: len(report.CaseCollisions),
		Warnings:       len(report.Warnings),
	}
	report.OK = report.Summary.Missing == 0 &&
		report.Summary.Extra == 0 &&
		report.Summary.Changed == 0 &&
		report.Summary.Unverified == 0 &&
		report.Summary.Unreadable == 0 &&
		report.Summary.ScanIssues == 0 &&
		report.Summary.Warnings == 0
	if report.OK {
		report.Status = "ok"
	} else {
		report.Status = "failed"
	}
	return report, nil
}

func manifestSources(manifests []ManifestFile) []string {
	sources := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		sources = append(sources, manifest.Source)
	}
	sort.Strings(sources)
	return sources
}

func sortFindings(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		return findings[i].RelativePath < findings[j].RelativePath
	})
}
