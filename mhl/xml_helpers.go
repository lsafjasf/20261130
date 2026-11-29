package mhl

import (
	"encoding/xml"
	"strings"
)

func attr(attrs []xml.Attr, names ...string) string {
	for _, want := range names {
		for _, a := range attrs {
			if strings.EqualFold(localName(a.Name), want) {
				return strings.TrimSpace(a.Value)
			}
		}
	}
	return ""
}

func firstChild(node xmlNode, names ...string) *xmlNode {
	for _, want := range names {
		for i := range node.Nodes {
			if strings.EqualFold(localName(node.Nodes[i].XMLName), want) {
				return &node.Nodes[i]
			}
		}
	}
	return nil
}
