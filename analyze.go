package conform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Options controls analysis.
type Options struct {
	// Destination overrides Manifest.Destination when non-empty.
	Destination string
}

type workItem struct {
	render      Render
	result      RenderResult
	identity    Identity
	hasIdentity bool
}

// Analyze resolves every render to a four-layer identity and produces a
// fail-closed publication plan. It never writes to the destination.
func Analyze(manifest Manifest, options Options) (*Report, error) {
	root := strings.TrimSpace(options.Destination)
	if root == "" {
		root = manifest.Destination
	}
	if root == "" {
		return nil, errors.New("destination is required (set manifest.destination or use -dest)")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve destination: %w", err)
	}
	if strings.ContainsRune(root, '\x00') {
		return nil, errors.New("destination contains a NUL byte")
	}

	report := &Report{
		Schema:      "shotconform/v1",
		Destination: root,
		Renders:     make([]RenderResult, len(manifest.Renders)),
		Unmatched:   []UnmatchedItem{},
		Conflicts:   []Conflict{},
		Actions:     []Action{},
	}
	items := make([]workItem, len(manifest.Renders))

	for index, render := range manifest.Renders {
		item := &items[index]
		item.render = render
		item.result = RenderResult{
			Index:       index,
			Label:       renderLabel(render.Label, index),
			File:        render.File,
			SourceMedia: render.SourceMedia,
			StartFrame:  render.StartFrame,
			EndFrame:    render.EndFrame,
			Status:      StatusUnique,
		}
		inspectRender(item, root)
	}

	groups := groupIdentities(items)
	for _, indexes := range groups {
		if len(indexes) < 2 {
			continue
		}
		reason := fmt.Sprintf("identity is shared by renders %s", formatIndexes(indexes))
		for _, index := range indexes {
			items[index].result.Status = StatusAmbiguous
			items[index].result.Reason = reason
		}
		report.Conflicts = append(report.Conflicts, Conflict{
			Kind:          "duplicate_identity",
			RenderIndexes: indexes,
			Message:       reason,
		})
	}

	for _, indexes := range groupDestinations(items) {
		if len(indexes) < 2 {
			continue
		}
		identityIDs := make(map[string]struct{})
		for _, index := range indexes {
			identityIDs[items[index].identity.ID()] = struct{}{}
		}
		if len(identityIDs) < 2 {
			continue
		}

		destination := items[indexes[0]].result.Destination
		reason := fmt.Sprintf("destination is also used by renders %s", formatIndexes(indexes))
		for _, index := range indexes {
			if items[index].result.Status == StatusUnique {
				items[index].result.Status = StatusConflict
				items[index].result.Reason = reason
			}
		}
		report.Conflicts = append(report.Conflicts, Conflict{
			Kind:          "destination_collision",
			RenderIndexes: indexes,
			Destination:   destination,
			Message:       reason,
		})
	}

	for index := range items {
		item := &items[index]
		if item.result.Status != StatusUnique {
			continue
		}
		action, conflict := inspectDestination(item)
		if conflict != nil {
			report.Conflicts = append(report.Conflicts, *conflict)
			continue
		}
		report.Actions = append(report.Actions, action)
	}

	for index := range items {
		item := &items[index]
		report.Renders[index] = item.result
		switch item.result.Status {
		case StatusUnique:
			report.Summary.Unique++
		case StatusAmbiguous:
			report.Summary.Ambiguous++
		case StatusInvalid:
			report.Summary.Invalid++
		case StatusConflict:
			report.Summary.Conflicts++
		}
		if item.result.Status != StatusUnique {
			report.Unmatched = append(report.Unmatched, UnmatchedItem{
				Index:        item.result.Index,
				Label:        item.result.Label,
				File:         item.result.File,
				ShotName:     item.result.ShotName,
				Version:      item.result.Version,
				StartFrame:   item.result.StartFrame,
				EndFrame:     item.result.EndFrame,
				SourceSHA256: item.result.SourceSHA256,
				IdentityID:   item.result.IdentityID,
				Status:       item.result.Status,
				Reason:       item.result.Reason,
			})
		}
	}
	for _, action := range report.Actions {
		if action.Kind == ActionCopy {
			report.Summary.ToCopy++
		} else {
			report.Summary.ToSkip++
		}
	}
	report.Summary.Renders = len(report.Renders)
	report.OK = len(report.Unmatched) == 0 && len(report.Conflicts) == 0
	return report, nil
}

func renderLabel(label string, index int) string {
	label = strings.TrimSpace(label)
	if label == "" {
		return fmt.Sprintf("render-%03d", index+1)
	}
	return label
}

func inspectRender(item *workItem, root string) {
	render := &item.render
	if strings.TrimSpace(render.File) == "" {
		item.reject(StatusInvalid, "render file is empty")
		return
	}
	info, err := os.Stat(render.File)
	if err != nil {
		item.reject(StatusInvalid, fmt.Sprintf("cannot stat render file: %v", err))
		return
	}
	if !info.Mode().IsRegular() {
		item.reject(StatusInvalid, "render file is not a regular file")
		return
	}

	sourceHash, err := resolveSourceHash(*render)
	if err != nil {
		item.reject(StatusInvalid, err.Error())
		return
	}
	identity, err := NewIdentity(
		render.ShotName,
		sourceHash,
		render.StartFrame,
		render.EndFrame,
		render.Version,
	)
	if err != nil {
		item.reject(StatusInvalid, err.Error())
		return
	}

	item.identity = identity
	item.hasIdentity = true
	item.result.ShotName = identity.ShotName
	item.result.Version = identity.Version
	item.result.StartFrame = identity.StartFrame
	item.result.EndFrame = identity.EndFrame
	item.result.SourceSHA256 = identity.SourceSHA256
	item.result.IdentityID = identity.ID()

	if render.Destination != "" {
		item.result.Destination = filepath.Clean(render.Destination)
	} else {
		item.result.Destination = defaultDestination(root, *render, identity)
	}
	if strings.ContainsRune(item.result.Destination, '\x00') {
		item.reject(StatusInvalid, "destination contains a NUL byte")
	}
}

func resolveSourceHash(render Render) (string, error) {
	var declared string
	var err error
	if strings.TrimSpace(render.SourceSHA256) != "" {
		declared, err = NormalizeSHA256(render.SourceSHA256)
		if err != nil {
			return "", fmt.Errorf("invalid declared source hash: %w", err)
		}
	}

	observed := ""
	if strings.TrimSpace(render.SourceMedia) != "" {
		observed, err = HashFile(render.SourceMedia)
		if err != nil {
			return "", fmt.Errorf("hash source media: %w", err)
		}
	}
	if observed == "" && declared == "" {
		return "", errors.New("source_media or source_sha256 is required")
	}
	if observed != "" && declared != "" && observed != declared {
		return "", fmt.Errorf("declared source hash does not match source media (%s != %s)", declared, observed)
	}
	if observed != "" {
		return observed, nil
	}
	return declared, nil
}

func defaultDestination(root string, render Render, identity Identity) string {
	rangeTag := fmt.Sprintf("%d-%d", identity.StartFrame, identity.EndFrame)
	filename := filepath.Base(render.File)
	return filepath.Join(
		root,
		safeComponent(identity.ShotName),
		safeComponent(identity.Version),
		rangeTag,
		identity.SourceSHA256,
		identity.ID()+"_"+filename,
	)
}

func safeComponent(value string) string {
	var builder strings.Builder
	for _, char := range strings.TrimSpace(value) {
		if char == '/' || char == '\\' || char == 0 || char < 0x20 {
			builder.WriteByte('_')
			continue
		}
		builder.WriteRune(char)
	}
	result := builder.String()
	if result == "" || result == "." || result == ".." {
		return "_"
	}
	return result
}

func (item *workItem) reject(status Status, reason string) {
	item.result.Status = status
	item.result.Reason = reason
	item.hasIdentity = false
}

func groupIdentities(items []workItem) [][]int {
	groups := make(map[string][]int)
	for index := range items {
		if !items[index].hasIdentity {
			continue
		}
		key := items[index].identity.Key()
		groups[key] = append(groups[key], index)
	}
	return sortedGroups(groups)
}

func groupDestinations(items []workItem) [][]int {
	groups := make(map[string][]int)
	for index := range items {
		if !items[index].hasIdentity || items[index].result.Destination == "" {
			continue
		}
		path := items[index].result.Destination
		groups[path] = append(groups[path], index)
	}
	return sortedGroups(groups)
}

func sortedGroups(groups map[string][]int) [][]int {
	result := make([][]int, 0, len(groups))
	for _, indexes := range groups {
		result = append(result, indexes)
	}
	sort.Slice(result, func(left, right int) bool {
		return result[left][0] < result[right][0]
	})
	return result
}

func inspectDestination(item *workItem) (Action, *Conflict) {
	action := Action{
		RenderIndex: item.result.Index,
		Source:      item.render.File,
		Destination: item.result.Destination,
		Kind:        ActionCopy,
	}
	info, err := os.Lstat(item.result.Destination)
	if errors.Is(err, os.ErrNotExist) {
		return action, nil
	}
	if err != nil {
		item.reject(StatusConflict, fmt.Sprintf("cannot inspect destination: %v", err))
		return Action{}, item.conflict("destination_unreadable", err.Error())
	}
	if !info.Mode().IsRegular() {
		item.reject(StatusConflict, "destination exists and is not a regular file")
		return Action{}, item.conflict("destination_not_regular", "destination exists and is not a regular file")
	}

	sourceHash, err := HashFile(item.render.File)
	if err != nil {
		item.reject(StatusConflict, fmt.Sprintf("cannot hash source render: %v", err))
		return Action{}, item.conflict("source_unreadable", err.Error())
	}
	destinationHash, err := HashFile(item.result.Destination)
	if err != nil {
		item.reject(StatusConflict, fmt.Sprintf("cannot hash existing destination: %v", err))
		return Action{}, item.conflict("destination_unreadable", err.Error())
	}
	if sourceHash == destinationHash {
		action.Kind = ActionSkip
		action.Reason = "destination already contains identical content"
		return action, nil
	}

	reason := "destination already exists with different content; it will not be overwritten"
	item.reject(StatusConflict, reason)
	return Action{}, item.conflict("destination_exists", reason)
}

func (item *workItem) conflict(kind, message string) *Conflict {
	return &Conflict{
		Kind:          kind,
		RenderIndexes: []int{item.result.Index},
		Destination:   item.result.Destination,
		Message:       message,
	}
}
