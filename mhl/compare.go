package mhl

import (
	"fmt"
	"sort"
)

type matchStatus int

const (
	matchChanged matchStatus = iota
	matchUnverified
	matchVerified
)

func compareRecord(expected expectedRecord, actual FileRecord) (matchStatus, []string) {
	if actual.Error != "" {
		return matchChanged, []string{"unreadable: " + actual.Error}
	}

	supported := supportedHashAlgorithms()
	var reasons []string
	if expected.size != nil && *expected.size != actual.Size {
		reasons = append(reasons, fmt.Sprintf(
			"size mismatch: expected %d, got %d", *expected.size, actual.Size,
		))
	}

	supportedSeen := false
	for _, hash := range expected.hashes {
		if _, ok := supported[hash.Algorithm]; !ok {
			continue
		}
		supportedSeen = true
		actualValue, ok := actual.Hashes[hash.Algorithm]
		if !ok {
			reasons = append(reasons, hash.Algorithm+" unavailable in computed copy hashes")
			continue
		}
		if actualValue != hash.Value {
			reasons = append(reasons, fmt.Sprintf(
				"%s mismatch: expected %s, got %s",
				hash.Algorithm, hash.Value, actualValue,
			))
		}
	}

	reasons = uniqueSorted(reasons)
	if len(reasons) > 0 {
		return matchChanged, reasons
	}
	if !supportedSeen {
		return matchUnverified, []string{
			"size matches but the manifest has no hash computable by the Go standard library",
		}
	}
	return matchVerified, nil
}

func bestComparison(records []expectedRecord, actual FileRecord) (matchStatus, []string) {
	bestStatus := matchUnverified
	var bestReasons []string
	for _, record := range records {
		status, reasons := compareRecord(record, actual)
		switch status {
		case matchVerified:
			return matchVerified, nil
		case matchUnverified:
			if bestStatus == matchUnverified && (bestReasons == nil || len(reasons) < len(bestReasons)) {
				bestReasons = reasons
			}
		case matchChanged:
			if bestStatus != matchChanged || bestReasons == nil || len(reasons) < len(bestReasons) {
				bestStatus = matchChanged
				bestReasons = reasons
			}
		}
	}
	return bestStatus, uniqueSorted(bestReasons)
}

func uniqueSorted(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
