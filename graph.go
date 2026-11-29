package vca

import (
	"fmt"
	"sort"
)

type memberKey struct {
	kind MemberKind
	id   string
}

// Builder collects VCA topology and freezes it into a Snapshot.
//
// A builder is not safe for concurrent use. It is expected to be used during
// project load or a graph-edit phase, not from the audio callback.
type Builder struct {
	groups   map[GroupID]struct{}
	channels map[ChannelID]struct{}
	members  map[GroupID]map[memberKey]struct{}
}

// NewBuilder returns an empty topology builder.
func NewBuilder() *Builder {
	return &Builder{
		groups:   make(map[GroupID]struct{}),
		channels: make(map[ChannelID]struct{}),
		members:  make(map[GroupID]map[memberKey]struct{}),
	}
}

// AddVCA adds a VCA group to the topology.
func (b *Builder) AddVCA(id GroupID) error {
	if id == "" {
		return fmt.Errorf("%w: VCA", ErrInvalidID)
	}
	if _, exists := b.groups[id]; exists {
		return fmt.Errorf("%w: VCA %q", ErrDuplicateID, id)
	}
	b.groups[id] = struct{}{}
	return nil
}

// AddChannel adds an audio channel to the topology.
func (b *Builder) AddChannel(id ChannelID) error {
	if id == "" {
		return fmt.Errorf("%w: channel", ErrInvalidID)
	}
	if _, exists := b.channels[id]; exists {
		return fmt.Errorf("%w: channel %q", ErrDuplicateID, id)
	}
	b.channels[id] = struct{}{}
	return nil
}

// AssignChannel makes channel a direct member of group.
//
// Duplicate assignments are idempotent and cannot double the channel gain.
func (b *Builder) AssignChannel(group GroupID, channel ChannelID) error {
	if _, exists := b.groups[group]; !exists {
		return fmt.Errorf("%w: %q", ErrUnknownVCA, group)
	}
	if _, exists := b.channels[channel]; !exists {
		return fmt.Errorf("%w: %q", ErrUnknownChannel, channel)
	}
	b.addMember(group, memberKey{kind: MemberChannel, id: string(channel)})
	return nil
}

// AssignVCA nests child under parent.
//
// Duplicate assignments are idempotent. Cycles are reported by Snapshot, where
// they can be validated together with the complete edited topology.
func (b *Builder) AssignVCA(parent, child GroupID) error {
	if _, exists := b.groups[parent]; !exists {
		return fmt.Errorf("%w: %q", ErrUnknownVCA, parent)
	}
	if _, exists := b.groups[child]; !exists {
		return fmt.Errorf("%w: %q", ErrUnknownVCA, child)
	}
	b.addMember(parent, memberKey{kind: MemberVCA, id: string(child)})
	return nil
}

func (b *Builder) addMember(group GroupID, member memberKey) {
	if b.members[group] == nil {
		b.members[group] = make(map[memberKey]struct{})
	}
	b.members[group][member] = struct{}{}
}

// Snapshot freezes membership into an immutable, indexed topology.
//
// Every VCA reachable from a channel is listed once for that channel. Cycle
// detection happens before the snapshot is returned.
func (b *Builder) Snapshot() (*Snapshot, error) {
	groups := sortedGroups(b.groups)
	channels := sortedChannels(b.channels)

	children := make(map[GroupID][]GroupID, len(groups))
	directParents := make(map[GroupID][]GroupID, len(groups))
	for _, group := range groups {
		for member := range b.members[group] {
			if member.kind != MemberVCA {
				continue
			}
			child := GroupID(member.id)
			children[group] = append(children[group], child)
			directParents[child] = append(directParents[child], group)
		}
	}
	for group := range children {
		sortGroups(children[group])
	}
	for group := range directParents {
		sortGroups(directParents[group])
	}
	if cycle := findCycle(groups, children); len(cycle) != 0 {
		return nil, &CycleError{Path: cycle}
	}

	snapshot := &Snapshot{
		groups:            groups,
		groupSet:          cloneGroupSet(b.groups),
		channels:          channels,
		channelSet:        cloneChannelSet(b.channels),
		direct:            make(map[GroupID][]Member, len(groups)),
		directParents:     directParents,
		controllingGroups: make(map[GroupID][]GroupID, len(groups)),
		controlling:       make(map[ChannelID][]GroupID, len(channels)),
		channelsByVCA:     make(map[GroupID][]ChannelID, len(groups)),
	}

	for _, group := range groups {
		members := make([]Member, 0, len(b.members[group]))
		for member := range b.members[group] {
			members = append(members, Member{Kind: member.kind, ID: member.id})
		}
		sort.Slice(members, func(i, j int) bool {
			if members[i].Kind != members[j].Kind {
				return members[i].Kind < members[j].Kind
			}
			return members[i].ID < members[j].ID
		})
		snapshot.direct[group] = members
	}

	for _, group := range groups {
		snapshot.controllingGroups[group] = expandAncestors(
			directParents[group], directParents,
		)
	}
	for _, channel := range channels {
		snapshot.controlling[channel] = collectControllingVCAs(
			channel, snapshot.direct, directParents,
		)
	}
	for _, group := range groups {
		for _, channel := range channels {
			if containsGroup(snapshot.controlling[channel], group) {
				snapshot.channelsByVCA[group] = append(
					snapshot.channelsByVCA[group], channel,
				)
			}
		}
	}

	return snapshot, nil
}

// Snapshot is an immutable VCA topology and membership index.
type Snapshot struct {
	groups            []GroupID
	groupSet          map[GroupID]struct{}
	channels          []ChannelID
	channelSet        map[ChannelID]struct{}
	direct            map[GroupID][]Member
	directParents     map[GroupID][]GroupID
	controllingGroups map[GroupID][]GroupID
	controlling       map[ChannelID][]GroupID
	channelsByVCA     map[GroupID][]ChannelID
}

// VCAIDs returns all VCA group IDs in stable sorted order.
func (s *Snapshot) VCAIDs() []GroupID {
	return append([]GroupID(nil), s.groups...)
}

// ChannelIDs returns all channel IDs in stable sorted order.
func (s *Snapshot) ChannelIDs() []ChannelID {
	return append([]ChannelID(nil), s.channels...)
}

// HasVCA reports whether group exists in the snapshot.
func (s *Snapshot) HasVCA(group GroupID) bool {
	_, ok := s.groupSet[group]
	return ok
}

// HasChannel reports whether channel exists in the snapshot.
func (s *Snapshot) HasChannel(channel ChannelID) bool {
	_, ok := s.channelSet[channel]
	return ok
}

// DirectMembers returns a copy of the direct members of group.
func (s *Snapshot) DirectMembers(group GroupID) []Member {
	return append([]Member(nil), s.direct[group]...)
}

// DirectParentVCAs returns the VCAs that directly contain group.
func (s *Snapshot) DirectParentVCAs(group GroupID) []GroupID {
	return append([]GroupID(nil), s.directParents[group]...)
}

// ControllingVCAs returns every VCA that affects channel, each listed once.
func (s *Snapshot) ControllingVCAs(channel ChannelID) []GroupID {
	return append([]GroupID(nil), s.controlling[channel]...)
}

// ChannelsForVCA returns every channel transitively controlled by group.
func (s *Snapshot) ChannelsForVCA(group GroupID) []ChannelID {
	return append([]ChannelID(nil), s.channelsByVCA[group]...)
}

func collectControllingVCAs(
	channel ChannelID,
	direct map[GroupID][]Member,
	parents map[GroupID][]GroupID,
) []GroupID {
	var seed []GroupID
	for group, members := range direct {
		for _, member := range members {
			if member.Kind == MemberChannel && member.ID == string(channel) {
				seed = append(seed, group)
			}
		}
	}
	return expandAncestors(seed, parents)
}

func expandAncestors(seed []GroupID, parents map[GroupID][]GroupID) []GroupID {
	queue := append([]GroupID(nil), seed...)
	sortGroups(queue)

	seen := make(map[GroupID]struct{}, len(queue))
	for len(queue) != 0 {
		group := queue[0]
		queue = queue[1:]
		if _, exists := seen[group]; exists {
			continue
		}
		seen[group] = struct{}{}
		queue = append(queue, parents[group]...)
	}

	result := make([]GroupID, 0, len(seen))
	for group := range seen {
		result = append(result, group)
	}
	sortGroups(result)
	return result
}

func findCycle(groups []GroupID, children map[GroupID][]GroupID) []GroupID {
	const (
		unvisited uint8 = iota
		visiting
		visited
	)

	state := make(map[GroupID]uint8, len(groups))
	position := make(map[GroupID]int, len(groups))
	var stack []GroupID
	var cycle []GroupID

	var visit func(GroupID) bool
	visit = func(group GroupID) bool {
		state[group] = visiting
		position[group] = len(stack)
		stack = append(stack, group)

		for _, child := range children[group] {
			switch state[child] {
			case unvisited:
				if visit(child) {
					return true
				}
			case visiting:
				start := position[child]
				cycle = append(cycle, stack[start:]...)
				cycle = append(cycle, child)
				return true
			}
		}

		stack = stack[:len(stack)-1]
		delete(position, group)
		state[group] = visited
		return false
	}

	for _, group := range groups {
		if state[group] == unvisited && visit(group) {
			return cycle
		}
	}
	return nil
}

func containsGroup(groups []GroupID, target GroupID) bool {
	index := sort.Search(len(groups), func(i int) bool {
		return groups[i] >= target
	})
	return index < len(groups) && groups[index] == target
}

func sortedGroups(set map[GroupID]struct{}) []GroupID {
	result := make([]GroupID, 0, len(set))
	for group := range set {
		result = append(result, group)
	}
	sortGroups(result)
	return result
}

func sortedChannels(set map[ChannelID]struct{}) []ChannelID {
	result := make([]ChannelID, 0, len(set))
	for channel := range set {
		result = append(result, channel)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i] < result[j]
	})
	return result
}

func sortGroups(groups []GroupID) {
	sort.Slice(groups, func(i, j int) bool {
		return groups[i] < groups[j]
	})
}

func cloneGroupSet(source map[GroupID]struct{}) map[GroupID]struct{} {
	result := make(map[GroupID]struct{}, len(source))
	for group := range source {
		result[group] = struct{}{}
	}
	return result
}

func cloneChannelSet(source map[ChannelID]struct{}) map[ChannelID]struct{} {
	result := make(map[ChannelID]struct{}, len(source))
	for channel := range source {
		result[channel] = struct{}{}
	}
	return result
}
