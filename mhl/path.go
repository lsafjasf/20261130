package mhl

import (
	"fmt"
	"path"
	"strings"
)

func normalizeRelativePath(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, `\`, "/"))
	if value == "" {
		return ""
	}
	value = path.Clean(value)
	if value == "." {
		return ""
	}
	return value
}

func validateRelativePath(value string) error {
	if value == "" {
		return fmt.Errorf("empty relative path")
	}
	if strings.IndexByte(value, 0) >= 0 {
		return fmt.Errorf("path contains NUL")
	}
	if strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") {
		return fmt.Errorf("absolute path is not allowed")
	}
	if len(value) >= 2 && value[1] == ':' &&
		((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z')) {
		return fmt.Errorf("absolute volume path is not allowed")
	}
	if value == ".." || strings.HasPrefix(value, "../") {
		return fmt.Errorf("path escapes the manifest root")
	}
	return nil
}

// foldPath is used only to report case collisions. Matching itself always
// uses the exact, case-sensitive relative path.
func foldPath(value string) string {
	return strings.ToLower(value)
}
