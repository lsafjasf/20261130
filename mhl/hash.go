package mhl

import (
	"strings"
)

var knownHashAlgorithms = map[string]struct{}{
	"md5":      {},
	"sha1":     {},
	"sha256":   {},
	"sha384":   {},
	"sha512":   {},
	"xxh64":    {},
	"xxh3":     {},
	"xxh128":   {},
	"xxhash":   {},
	"xxhash64": {},
	"c4":       {},
}

func canonicalAlgorithm(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer("-", "", "_", "", " ", "").Replace(value)
	switch value {
	case "sha2", "sha2256", "sha256":
		return "sha256"
	case "sha1":
		return "sha1"
	case "sha2sha384", "sha384":
		return "sha384"
	case "sha2sha512", "sha512":
		return "sha512"
	case "md5":
		return "md5"
	case "xxhash64":
		return "xxhash64"
	case "xxhash":
		return "xxhash"
	default:
		return value
	}
}

func collectHashes(node xmlNode) []Hash {
	var hashes []Hash
	seen := make(map[string]struct{})

	var walk func(xmlNode)
	walk = func(parent xmlNode) {
		for _, child := range parent.Nodes {
			name := localName(child.XMLName)
			switch name {
			case "path", "file", "filename", "name", "size", "filesize",
				"length", "previouspath", "previous_path", "metadata", "null":
				continue
			}

			algorithm := canonicalAlgorithm(attr(child.Attrs, "algorithm", "alg", "type", "name"))
			if algorithm == "" {
				candidate := canonicalAlgorithm(name)
				if _, ok := knownHashAlgorithms[candidate]; ok {
					algorithm = candidate
				}
			}

			value := hashValue(child)
			if algorithm != "" && value != "" {
				action := attr(child.Attrs, "action", "result", "status")
				key := algorithm + "\x00" + value + "\x00" + action
				if _, exists := seen[key]; !exists {
					seen[key] = struct{}{}
					hashes = append(hashes, Hash{
						Algorithm: algorithm,
						Value:     normalizeHashValue(algorithm, value),
						Action:    action,
					})
				}
				continue
			}

			// Containers such as <hashes>, <digest>, or a vendor extension may
			// wrap the actual algorithm element.
			walk(child)
		}
	}
	walk(node)
	return hashes
}

func hashValue(node xmlNode) string {
	if value := strings.TrimSpace(node.Text); value != "" {
		return value
	}
	return strings.TrimSpace(attr(node.Attrs, "value", "digest", "hash", "checksum"))
}

func normalizeHashValue(algorithm, value string) string {
	value = strings.TrimSpace(value)
	if algorithm == "c4" {
		return value
	}
	return strings.ToLower(value)
}

// supportedHashAlgorithms returns algorithms that can be computed with the Go
// standard library. Unknown MHL algorithms still participate in path matching,
// but cannot provide an independent content check here.
func supportedHashAlgorithms() map[string]struct{} {
	return map[string]struct{}{
		"md5":    {},
		"sha1":   {},
		"sha256": {},
		"sha384": {},
		"sha512": {},
	}
}
