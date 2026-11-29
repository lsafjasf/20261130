// Package mhl parses ASC MHL manifests and verifies a copied media tree
// against the relative paths, sizes, and hashes recorded in the manifest.
package mhl

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Hash is one digest recorded for a file.
type Hash struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"value"`
	Action    string `json:"action,omitempty"`
}

// Entry is one file record in an ASC MHL manifest. Size is nil when the
// manifest does not record it.
type Entry struct {
	RelativePath string `json:"relativePath"`
	PreviousPath string `json:"previousPath,omitempty"`
	Size         *int64 `json:"size,omitempty"`
	Hashes       []Hash `json:"hashes,omitempty"`
	Action       string `json:"action,omitempty"`
	Source       string `json:"source"`
}

// ManifestFile is a parsed ASC MHL XML file.
type ManifestFile struct {
	Source      string   `json:"source"`
	Root        string   `json:"root"`
	Version     string   `json:"version,omitempty"`
	HistoryRoot string   `json:"historyRoot,omitempty"`
	Entries     []Entry  `json:"entries"`
	References  []string `json:"references,omitempty"`
}

type xmlNode struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Text    string     `xml:",chardata"`
	Nodes   []xmlNode  `xml:",any"`
}

func localName(name xml.Name) string {
	if i := strings.IndexByte(name.Local, '}'); i >= 0 {
		name.Local = name.Local[i+1:]
	}
	return strings.ToLower(name.Local)
}

// ParseManifest reads one ASC MHL XML document. Both the v1 <hash><file>
// layout and the v2 <hash><path> layout are supported.
func ParseManifest(r io.Reader, source string) (ManifestFile, error) {
	dec := xml.NewDecoder(r)
	dec.Strict = false

	result := ManifestFile{Source: source}
	seenRoot := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, fmt.Errorf("%s: parse XML: %w", source, err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}

		name := localName(start.Name)
		if !seenRoot {
			seenRoot = true
			result.Root = name
			if name != "hashlist" && name != "mhl" && name != "mlh" {
				return result, fmt.Errorf("%s: unsupported XML root %q", source, name)
			}
			result.Version = attr(start.Attr, "version")
			continue
		}

		switch name {
		case "hash", "file":
			var node xmlNode
			if err := dec.DecodeElement(&node, &start); err != nil {
				return result, fmt.Errorf("%s: parse <%s>: %w", source, name, err)
			}
			entry, ok, err := entryFromNode(node, source)
			if err != nil {
				return result, err
			}
			if ok {
				result.Entries = append(result.Entries, entry)
			}
		case "hashlistreference", "ascmhlreference", "reference":
			var node xmlNode
			if err := dec.DecodeElement(&node, &start); err != nil {
				return result, fmt.Errorf("%s: parse <%s>: %w", source, name, err)
			}
			if reference := referencePath(node); reference != "" {
				result.References = append(result.References, reference)
			}
		}
	}

	if !seenRoot {
		return result, fmt.Errorf("%s: empty XML document", source)
	}
	if result.Version == "" {
		result.Version = "unknown"
	}
	return result, nil
}

// ParseManifestFile opens and parses a manifest from disk.
func ParseManifestFile(filename string) (ManifestFile, error) {
	f, err := os.Open(filename)
	if err != nil {
		return ManifestFile{}, fmt.Errorf("open manifest: %w", err)
	}
	defer f.Close()

	manifest, err := ParseManifest(f, filename)
	if err != nil {
		return ManifestFile{}, err
	}
	return manifest, nil
}

func entryFromNode(node xmlNode, source string) (Entry, bool, error) {
	entry := Entry{
		Source: source,
		Action: attr(node.Attrs, "action"),
	}

	pathNode := firstChild(node, "path", "file", "filename", "name")
	if pathNode == nil {
		if value := attr(node.Attrs, "path"); value != "" {
			entry.RelativePath = normalizeRelativePath(value)
		}
	} else {
		entry.RelativePath = normalizeRelativePath(pathNode.Text)
		if entry.RelativePath == "" {
			entry.RelativePath = normalizeRelativePath(attr(pathNode.Attrs, "path"))
		}
		if entry.RelativePath == "" {
			entry.RelativePath = normalizeRelativePath(attr(pathNode.Attrs, "file"))
		}
	}

	if entry.RelativePath == "" {
		return Entry{}, false, nil
	}
	if err := validateRelativePath(entry.RelativePath); err != nil {
		return Entry{}, false, fmt.Errorf("%s: %q: %w", source, entry.RelativePath, err)
	}

	var sizeText string
	if pathNode != nil {
		sizeText = attr(pathNode.Attrs, "size")
	}
	if sizeText == "" {
		sizeText = attr(node.Attrs, "size")
	}
	if sizeText == "" {
		if sizeNode := firstChild(node, "size", "filesize", "length"); sizeNode != nil {
			sizeText = sizeNode.Text
		}
	}
	if sizeText != "" {
		size, err := strconv.ParseInt(strings.TrimSpace(sizeText), 10, 64)
		if err != nil || size < 0 {
			return Entry{}, false, fmt.Errorf("%s: %q: invalid size %q", source, entry.RelativePath, sizeText)
		}
		entry.Size = &size
	}

	if previous := firstChild(node, "previouspath", "previous_path"); previous != nil {
		entry.PreviousPath = normalizeRelativePath(previous.Text)
	}
	entry.Hashes = collectHashes(node)
	return entry, true, nil
}

func referencePath(node xmlNode) string {
	if p := firstChild(node, "path", "file", "filename"); p != nil {
		return normalizeRelativePath(p.Text)
	}
	return normalizeRelativePath(attr(node.Attrs, "path"))
}
