// Package catalog merges botocore data and the Builder Center capabilities
// into one catalog. Each real-world thing (region, service, operation,
// CloudFormation resource) becomes exactly one entry, whatever number of
// sources describe it.
package catalog

import (
	"sort"
	"strings"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/internal/aws"
)

// Input is everything the merge reads.
type Input struct {
	Partitions   aws.PartitionSchemas
	Services     aws.ServiceSchemas
	Endpoints    aws.RegionSchemas
	Capabilities capabilities.Snapshot
	Overrides    Overrides
}

// Output is the merged dataset. Availability is the shared table of region
// statuses that the availability keys point into; the empty key means "no data".
type Output struct {
	Partitions   []aws.Partition
	Regions      []aws.Region
	Services     []aws.Service
	Offerings    []aws.Node
	CFN          []aws.Node
	Availability map[string]aws.RegionStatus
	Unmapped     aws.UnmappedReport
	NewRegions   []string
}

// Merge builds the dataset. It is deterministic: the same input always yields
// the same output, so an unchanged night produces no diff.
func Merge(in Input) Output {
	m := &merger{in: in, sets: newSetTable()}
	m.index()

	var out Output
	out.Partitions = m.partitions()
	out.Regions, out.NewRegions = m.regions()
	m.offerings()
	out.Offerings = m.offeringNodes
	ops := m.operations()
	out.Services = m.services(ops)
	out.CFN = m.cloudFormation()
	out.Availability = m.sets.table
	out.Unmapped = m.unmapped
	return out
}

type merger struct {
	in   Input
	sets *setTable

	byNorm         map[string][]string // normalised name -> service ids
	byPrefix       map[string][]string // endpoint prefix -> service ids (several services can share one)
	idsByNorm      map[string]string   // normalised ServiceId -> service id (unique only)
	endpointRegion map[string]map[string]bool

	offeringNodes   []aws.Node
	offeringService map[string][]string // service id -> offering names
	offeringStatus  map[string]statusMap
	unmapped        aws.UnmappedReport
}

func (m *merger) index() {
	m.byNorm = map[string][]string{}
	m.byPrefix = map[string][]string{}
	m.idsByNorm = map[string]string{}
	for id, s := range m.in.Services {
		m.byNorm[normalise(id)] = appendUnique(m.byNorm[normalise(id)], id)
		m.byNorm[normalise(s.ServiceFullName)] = appendUnique(m.byNorm[normalise(s.ServiceFullName)], id)
		m.idsByNorm[normalise(id)] = id
		if s.EndpointPrefix != "" {
			m.byPrefix[s.EndpointPrefix] = appendUnique(m.byPrefix[s.EndpointPrefix], id)
		}
	}

	// Which regions each service has an endpoint in, from botocore.
	m.endpointRegion = map[string]map[string]bool{}
	unresolved := map[string]bool{}
	for _, p := range m.in.Endpoints {
		for _, r := range p.Regions {
			for _, key := range r.Services {
				ids := m.byPrefix[key]
				if id, ok := m.in.Overrides.Endpoints[key]; ok {
					if _, known := m.in.Services[id]; known {
						ids = []string{id}
					}
				}
				if len(ids) == 0 {
					if id, ok := m.idsByNorm[normalise(key)]; ok {
						ids = []string{id}
					}
				}
				if len(ids) == 0 {
					unresolved[key] = true
					continue
				}
				for _, id := range ids {
					if m.endpointRegion[id] == nil {
						m.endpointRegion[id] = map[string]bool{}
					}
					m.endpointRegion[id][r.RegionName] = true
				}
			}
		}
	}
	m.unmapped.Endpoints = sortedKeys(unresolved)
}

// resolveName maps a Builder Center marketing name to a service id. primary
// is false for a link-only relation that must not feed availability.
func (m *merger) resolveName(name string) (id string, primary, ok bool) {
	if id, ok := m.in.Overrides.Services[name]; ok {
		_, known := m.in.Services[id]
		return id, true, known
	}
	if id, ok := m.in.Overrides.Related[name]; ok {
		_, known := m.in.Services[id]
		return id, false, known
	}
	candidates := []string{normalise(name)}
	if inner := parenthetical(name); inner != "" {
		candidates = append(candidates, normalise(stripParenthetical(name)), normalise(inner))
	}
	for _, c := range candidates {
		if ids := m.byNorm[c]; len(ids) == 1 {
			return ids[0], true, true
		}
	}
	return "", false, false
}

func (m *merger) partitions() []aws.Partition {
	out := make([]aws.Partition, 0, len(m.in.Partitions))
	for _, p := range m.in.Partitions {
		out = append(out, aws.Partition{
			ID: p.ID, RegionRegex: p.RegionRegex, DNSSuffix: p.DNSSuffix,
			DualStackDNSSuffix: p.DualStackDNSSuffix, ImplicitGlobalRegion: p.ImplicitGlobalRegion,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m *merger) regions() ([]aws.Region, []string) {
	// botocore endpoint keys per region.
	endpoints := map[string][]string{}
	for _, p := range m.in.Endpoints {
		for _, r := range p.Regions {
			endpoints[p.PartitionID+"/"+r.RegionName] = r.Services
		}
	}

	byID := map[string]int{}
	var out []aws.Region
	for _, p := range m.in.Partitions {
		for _, r := range p.Regions {
			byID[r.RegionId] = len(out)
			out = append(out, aws.Region{
				ID:        r.RegionId,
				Name:      r.RegionName,
				Partition: p.ID,
				Global:    strings.HasSuffix(r.RegionId, "-global"),
				Endpoints: sortedStrings(endpoints[p.ID+"/"+r.RegionId]),
			})
		}
	}

	var added []string
	for _, r := range m.in.Capabilities.Regions {
		caps := &aws.RegionCapabilities{
			Status:         r.AvailabilityStatus,
			CloudFormation: r.CloudFormationResource,
			Features:       r.Feature,
			Operations:     r.Operation,
		}
		if i, ok := byID[r.RegionName]; ok {
			out[i].Capabilities = caps
			if out[i].Name == "" {
				out[i].Name = r.LongName
			}
			continue
		}
		// A region botocore has not shipped yet: an early signal worth keeping.
		byID[r.RegionName] = len(out)
		out = append(out, aws.Region{ID: r.RegionName, Name: r.LongName, Partition: r.Partition, Unreleased: true, Capabilities: caps})
		added = append(added, r.RegionName)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Partition != out[j].Partition {
			return out[i].Partition < out[j].Partition
		}
		return out[i].ID < out[j].ID
	})
	sort.Strings(added)
	return out, added
}

// offerings merges Builder Center marketing entries. Entries sharing a name
// become one, with region statuses combined.
func (m *merger) offerings() {
	m.offeringService = map[string][]string{}
	m.offeringStatus = map[string]statusMap{}

	items := m.in.Capabilities.Services
	children := map[string][]capabilities.Item{}
	var roots []capabilities.Item
	for _, it := range items {
		if it.ParentID == "" {
			roots = append(roots, it)
		} else {
			children[it.ParentID] = append(children[it.ParentID], it)
		}
	}

	groups := map[string]*tree{}
	var order []string
	for _, root := range roots {
		key := strings.TrimSpace(root.Name)
		g, ok := groups[key]
		if !ok {
			g = newTree(root, false)
			groups[key] = g
			order = append(order, key)
		}
		g.absorb(root, children)
	}

	sort.Strings(order)
	unmapped := map[string]bool{}
	for _, name := range order {
		g := groups[name]
		node := g.build(m.sets)
		if id, primary, ok := m.resolveName(name); ok {
			node.Service = id
			m.offeringService[id] = append(m.offeringService[id], name)
			if primary {
				m.offeringStatus[id] = mergeStatusMaps(m.offeringStatus[id], g.status)
			}
		} else {
			unmapped[name] = true
		}
		m.offeringNodes = append(m.offeringNodes, node)
	}
	m.unmapped.Offerings = sortedKeys(unmapped)
}

func (m *merger) services(ops map[string]serviceOperations) []aws.Service {
	ids := make([]string, 0, len(m.in.Services))
	for id := range m.in.Services {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]aws.Service, 0, len(ids))
	for _, id := range ids {
		s := m.in.Services[id]
		svc := aws.Service{
			ID:                   id,
			Name:                 s.ServiceFullName,
			EndpointPrefix:       s.EndpointPrefix,
			APIVersion:           s.APIVersion,
			GlobalEndpoint:       s.GlobalEndpoint,
			SignatureVersion:     s.SignatureVersion,
			Protocol:             s.Protocol,
			JSONVersion:          s.JSONVersion,
			TargetPrefix:         s.TargetPrefix,
			Offerings:            sortedStrings(m.offeringService[id]),
			Operations:           ops[id].SDK,
			UnreleasedOperations: ops[id].Unreleased,
		}

		status, conflicts := combineAvailability(m.offeringStatus[id], m.endpointRegion[id])
		svc.Conflicts = conflicts
		svc.Availability = m.sets.id(status)
		out = append(out, svc)
	}
	return out
}

// combineAvailability merges Builder Center statuses with botocore endpoint
// presence. The Builder Center wins where it speaks; endpoints fill the
// regions it is silent on. A region where they disagree is a conflict.
func combineAvailability(cap statusMap, endpoints map[string]bool) (aws.RegionStatus, []string) {
	merged := statusMap{}
	for r, a := range cap {
		merged[r] = a
	}
	var conflicts []string
	for r := range endpoints {
		switch merged[r] {
		case "":
			merged[r] = aws.Available
		case aws.Available:
		default:
			conflicts = append(conflicts, r)
		}
	}
	sort.Strings(conflicts)
	return merged.toStatus(), conflicts
}

// operations returns, per service id, its operations with their availability keys.
func (m *merger) operations() map[string]serviceOperations {
	// Builder Center service ids are botocore ServiceIds, up to punctuation.
	capStatus := map[string]map[string]statusMap{}
	svcOfItem := map[string]string{}
	unmapped := map[string]bool{}
	for _, it := range m.in.Capabilities.API {
		if it.Type != "SdkService" {
			continue
		}
		if id, ok := m.resolveSDK(it.ID); ok {
			svcOfItem[it.ID] = id
		} else {
			unmapped[it.ID] = true
		}
	}
	for _, it := range m.in.Capabilities.API {
		if it.Type != "Operation" {
			continue
		}
		id, ok := svcOfItem[it.ParentID]
		if !ok {
			continue
		}
		if capStatus[id] == nil {
			capStatus[id] = map[string]statusMap{}
		}
		if capStatus[id][it.Name] == nil {
			capStatus[id][it.Name] = statusMap{}
		}
		capStatus[id][it.Name].add(it)
	}
	m.unmapped.SDKServices = sortedKeys(unmapped)

	ids := make([]string, 0, len(m.in.Services))
	for id := range m.in.Services {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := map[string]serviceOperations{}
	for _, id := range ids {
		var ops serviceOperations
		sdk := map[string]bool{}
		for _, op := range m.in.Services[id].Operations {
			sdk[op] = true
		}
		key := func(op string) string {
			if st, ok := capStatus[id][op]; ok {
				return m.sets.id(st.toStatus())
			}
			return ""
		}
		for op := range sdk {
			if ops.SDK == nil {
				ops.SDK = map[string]string{}
			}
			ops.SDK[op] = key(op)
		}
		// Operations only the Builder Center lists: early signal, kept apart so
		// the SDK list stays what botocore publishes.
		for op := range capStatus[id] {
			if !sdk[op] {
				if ops.Unreleased == nil {
					ops.Unreleased = map[string]string{}
				}
				ops.Unreleased[op] = key(op)
			}
		}
		out[id] = ops
	}
	return out
}

// serviceOperations are one service's operations with their availability keys.
type serviceOperations struct {
	// SDK operations are in botocore.
	SDK map[string]string
	// Unreleased operations are only in the Builder Center so far.
	Unreleased map[string]string
}

func (m *merger) resolveSDK(name string) (string, bool) {
	if id, ok := m.in.Overrides.SDKServices[name]; ok {
		_, known := m.in.Services[id]
		return id, known
	}
	id, ok := m.idsByNorm[normalise(name)]
	return id, ok
}

func (m *merger) cloudFormation() []aws.Node {
	items := m.in.Capabilities.CloudFormation
	children := map[string][]capabilities.Item{}
	var roots []capabilities.Item
	for _, it := range items {
		if it.ParentID == "" {
			roots = append(roots, it)
		} else {
			children[it.ParentID] = append(children[it.ParentID], it)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].ID < roots[j].ID })

	unmapped := map[string]bool{}
	var out []aws.Node
	for _, root := range roots {
		t := newTree(root, true)
		t.absorb(root, children)
		node := t.build(m.sets)
		if id, ok := m.resolveCFN(root.ID); ok {
			node.Service = id
		} else {
			unmapped[root.ID] = true
		}
		out = append(out, node)
	}
	m.unmapped.CloudFormation = sortedKeys(unmapped)
	return out
}

// resolveCFN maps "AWS::Service" to a service id.
func (m *merger) resolveCFN(name string) (string, bool) {
	if id, ok := m.in.Overrides.CloudFormation[name]; ok {
		_, known := m.in.Services[id]
		return id, known
	}
	short := strings.TrimPrefix(name, "AWS::")
	if id, ok := m.idsByNorm[normalise(short)]; ok {
		return id, true
	}
	if ids := m.byNorm[normalise(short)]; len(ids) == 1 {
		return ids[0], true
	}
	if ids := m.byPrefix[strings.ToLower(short)]; len(ids) == 1 {
		return ids[0], true
	}
	return "", false
}

func appendUnique(in []string, v string) []string {
	for _, e := range in {
		if e == v {
			return in
		}
	}
	return append(in, v)
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
