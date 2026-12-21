// Package catalog is the merged view of AWS regions, services, operations and
// CloudFormation resources. botocore (the SDK) and the AWS Builder Center
// capabilities are combined at generation time, so each thing appears exactly
// once with its SDK metadata and its regional availability together.
//
// Availability uses four lists (available, not available, planned, planning).
// A region in none of them is unknown, which is not the same as unavailable:
// the Builder Center does not cover every partition.
//
// The values returned share data with an in-memory cache. Treat them, and the
// slices inside them, as read-only.
package catalog

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/myerscode/aws-meta/internal/aws"
	"github.com/myerscode/aws-meta/pkg/data"
)

// ErrNotFound is returned when an id is not in the catalog.
var ErrNotFound = errors.New("not found")

// ServiceInfo is one AWS service, keyed by its botocore ServiceId.
type ServiceInfo struct {
	ID               string
	Name             string
	EndpointPrefix   string
	APIVersion       string
	GlobalEndpoint   string
	SignatureVersion string
	Protocol         string
	JSONVersion      string
	TargetPrefix     string
	// Offerings are the names of the Builder Center products linked to the
	// service. They are read from the offerings, which hold the link.
	Offerings    []string
	Availability aws.RegionStatus
}

// Node is one entry of a tree: a Builder Center offering and its features, or
// a CloudFormation service, resource type, config or property.
type Node struct {
	Name string
	// Kind is the Builder Center or CloudFormation type of the entry.
	Kind string
	URL  string
	// Service is the botocore ServiceId the entry resolved to, when one did.
	Service      string
	Availability aws.RegionStatus
	Children     []Node
}

// Operation is one API operation of a service.
type Operation struct {
	Name string
	// Availability has data only when the Builder Center knows the operation.
	Availability aws.RegionStatus
	// Unreleased marks an operation only the Builder Center lists so far.
	Unreleased bool
}

// RegionServices lists service ids by their status in one region.
type RegionServices struct {
	Available    []string
	NotAvailable []string
	Planned      []string
	Planning     []string
}

// loaded caches one parsed dataset. The manifests are embedded and immutable,
// so parsing once per process is enough.
type loaded[T any] struct {
	once sync.Once
	val  T
	err  error
}

func (l *loaded[T]) get(read func() (T, error)) (T, error) {
	l.once.Do(func() { l.val, l.err = read() })
	return l.val, l.err
}

// store holds the caches for one manifest source. Tests swap in a fixture.
type store struct {
	reader     data.Reader
	regions    loaded[[]aws.Region]
	raw        loaded[[]aws.Service]
	sets       loaded[map[string]aws.RegionStatus]
	services   loaded[[]ServiceInfo]
	offerings  loaded[[]Node]
	cfn        loaded[[]Node]
	operations loaded[map[string][]Operation]
	meta       loaded[aws.Meta]
}

var current = &store{reader: data.Embedded()}

func (s *store) status(set string) (aws.RegionStatus, error) {
	if set == "" {
		return aws.RegionStatus{}, nil
	}
	table, err := s.sets.get(s.reader.Availability)
	if err != nil {
		return aws.RegionStatus{}, err
	}
	st, ok := table[set]
	if !ok {
		return aws.RegionStatus{}, fmt.Errorf("catalog data refers to unknown status %q", set)
	}
	return st, nil
}

func (s *store) nodes(raw []aws.Node) ([]Node, error) {
	out := make([]Node, 0, len(raw))
	for _, n := range raw {
		st, err := s.status(n.Availability)
		if err != nil {
			return nil, err
		}
		kids, err := s.nodes(n.Children)
		if err != nil {
			return nil, err
		}
		if len(kids) == 0 {
			kids = nil
		}
		out = append(out, Node{Name: n.Name, Kind: n.Kind, URL: n.URL, Service: n.Service, Availability: st, Children: kids})
	}
	return out, nil
}

// Meta returns the provenance of the catalog.
func Meta() (aws.Meta, error) { return current.meta.get(current.reader.Meta) }

// DataVersion is the botocore release the catalog was generated against.
func DataVersion() (string, error) {
	m, err := Meta()
	return m.BotocoreVersion, err
}

// GeneratedAt is when the catalog data last changed.
func GeneratedAt() (time.Time, error) {
	m, err := Meta()
	if err != nil {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339, m.GeneratedAt)
}

// Regions returns every region of every partition, sorted by partition then id.
func Regions() ([]aws.Region, error) { return current.regions.get(current.reader.Regions) }

// Region returns one region by id.
func Region(id string) (aws.Region, error) {
	all, err := Regions()
	if err != nil {
		return aws.Region{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return aws.Region{}, fmt.Errorf("region %q: %w", id, ErrNotFound)
}

// Services returns every service, sorted by id (the botocore ServiceId).
func Services() ([]ServiceInfo, error) {
	return current.services.get(func() ([]ServiceInfo, error) {
		raw, err := current.raw.get(current.reader.Services)
		if err != nil {
			return nil, err
		}
		offered, err := offeringNames()
		if err != nil {
			return nil, err
		}
		out := make([]ServiceInfo, 0, len(raw))
		for _, s := range raw {
			st, err := current.status(s.Availability)
			if err != nil {
				return nil, err
			}
			out = append(out, ServiceInfo{
				ID: s.ID, Name: s.Name, EndpointPrefix: s.EndpointPrefix, APIVersion: s.APIVersion,
				GlobalEndpoint: s.GlobalEndpoint, SignatureVersion: s.SignatureVersion, Protocol: s.Protocol,
				JSONVersion: s.JSONVersion, TargetPrefix: s.TargetPrefix,
				Offerings: offered[s.ID], Availability: st,
			})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
		return out, nil
	})
}

// Service returns one service by botocore ServiceId, such as "S3".
func Service(id string) (ServiceInfo, error) {
	all, err := Services()
	if err != nil {
		return ServiceInfo{}, err
	}
	i := sort.Search(len(all), func(i int) bool { return all[i].ID >= id })
	if i < len(all) && all[i].ID == id {
		return all[i], nil
	}
	return ServiceInfo{}, fmt.Errorf("service %q: %w", id, ErrNotFound)
}

// ServiceAvailability returns where a service is available, planned and so on.
func ServiceAvailability(id string) (aws.RegionStatus, error) {
	s, err := Service(id)
	if err != nil {
		return aws.RegionStatus{}, err
	}
	return s.Availability, nil
}

// ServicesInRegion groups every service with data for the region by status.
// Services with no data for the region are left out (unknown).
func ServicesInRegion(regionID string) (RegionServices, error) {
	if _, err := Region(regionID); err != nil {
		return RegionServices{}, err
	}
	all, err := Services()
	if err != nil {
		return RegionServices{}, err
	}
	var out RegionServices
	for _, s := range all {
		switch s.Availability.Status(regionID) {
		case aws.Available:
			out.Available = append(out.Available, s.ID)
		case aws.NotAvailable:
			out.NotAvailable = append(out.NotAvailable, s.ID)
		case aws.Planned:
			out.Planned = append(out.Planned, s.ID)
		case aws.Planning:
			out.Planning = append(out.Planning, s.ID)
		}
	}
	return out, nil
}

// Operations returns a service's operations, sorted by name.
func Operations(serviceID string) ([]Operation, error) {
	all, err := current.operations.get(func() (map[string][]Operation, error) {
		raw, err := current.raw.get(current.reader.Services)
		if err != nil {
			return nil, err
		}
		out := make(map[string][]Operation, len(raw))
		for _, svc := range raw {
			list := make([]Operation, 0, len(svc.Operations)+len(svc.UnreleasedOperations))
			for name, key := range svc.Operations {
				st, err := current.status(key)
				if err != nil {
					return nil, err
				}
				list = append(list, Operation{Name: name, Availability: st})
			}
			for name, key := range svc.UnreleasedOperations {
				st, err := current.status(key)
				if err != nil {
					return nil, err
				}
				list = append(list, Operation{Name: name, Availability: st, Unreleased: true})
			}
			sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
			out[svc.ID] = list
		}
		return out, nil
	})
	if err != nil {
		return nil, err
	}
	ops, ok := all[serviceID]
	if !ok {
		return nil, fmt.Errorf("service %q: %w", serviceID, ErrNotFound)
	}
	return ops, nil
}

// offeringNames lists, per service id, the names of the offerings linked to it.
func offeringNames() (map[string][]string, error) {
	nodes, err := Offerings()
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, n := range nodes {
		if n.Service != "" {
			out[n.Service] = append(out[n.Service], n.Name)
		}
	}
	for id := range out {
		sort.Strings(out[id])
	}
	return out, nil
}

// Offerings returns the Builder Center product entries. Each node's children
// are its features, and Service is the botocore ServiceId when one matched.
func Offerings() ([]Node, error) {
	return current.offerings.get(func() ([]Node, error) {
		raw, err := current.reader.Offerings()
		if err != nil {
			return nil, err
		}
		return current.nodes(raw)
	})
}

// CloudFormation returns the CloudFormation availability trees: service,
// resource type, then config and property nodes.
func CloudFormation() ([]Node, error) {
	return current.cfn.get(func() ([]Node, error) {
		raw, err := current.reader.CloudFormation()
		if err != nil {
			return nil, err
		}
		return current.nodes(raw)
	})
}

// CloudFormationResource finds a node by its full id, such as "AWS::S3::Bucket".
func CloudFormationResource(id string) (Node, error) {
	roots, err := CloudFormation()
	if err != nil {
		return Node{}, err
	}
	if n, ok := find(roots, id); ok {
		return n, nil
	}
	return Node{}, fmt.Errorf("resource %q: %w", id, ErrNotFound)
}

// find walks down the tree: a child's name is the parent's name plus a suffix.
func find(nodes []Node, id string) (Node, bool) {
	for _, n := range nodes {
		if n.Name == id {
			return n, true
		}
		if len(id) > len(n.Name) && id[:len(n.Name)] == n.Name {
			if c, ok := find(n.Children, id); ok {
				return c, true
			}
		}
	}
	return Node{}, false
}
