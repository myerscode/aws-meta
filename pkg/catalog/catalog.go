// Package catalog is the merged view of AWS regions, services, operations and
// CloudFormation resources. botocore (the SDK) and the AWS Builder Center
// capabilities are combined at generation time, so each thing appears exactly
// once with its SDK metadata and its regional availability together.
//
// Availability uses four lists (available, not available, planned, planning).
// A region in none of them is unknown, which is not the same as unavailable:
// the Builder Center does not cover every partition.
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

// loaded caches one parsed manifest. The manifests are embedded and immutable,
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

var (
	regions    loaded[[]aws.CatalogRegion]
	services   loaded[[]aws.CatalogService]
	offerings  loaded[[]aws.CatalogNode]
	operations loaded[aws.CatalogOperations]
	cfn        loaded[[]aws.CatalogNode]
	sets       loaded[map[string]aws.RegionStatus]
	meta       loaded[aws.CatalogMeta]
)

// Meta returns the provenance of the catalog.
func Meta() (aws.CatalogMeta, error) { return meta.get(data.CatalogMetaManifest) }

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
func Regions() ([]aws.CatalogRegion, error) { return regions.get(data.CatalogRegionsManifest) }

// Region returns one region by id.
func Region(id string) (aws.CatalogRegion, error) {
	all, err := Regions()
	if err != nil {
		return aws.CatalogRegion{}, err
	}
	for _, r := range all {
		if r.ID == id {
			return r, nil
		}
	}
	return aws.CatalogRegion{}, fmt.Errorf("region %q: %w", id, ErrNotFound)
}

// Services returns every service, sorted by id (the botocore ServiceId).
func Services() ([]aws.CatalogService, error) { return services.get(data.CatalogServicesManifest) }

// Service returns one service by botocore ServiceId, such as "S3".
func Service(id string) (aws.CatalogService, error) {
	all, err := Services()
	if err != nil {
		return aws.CatalogService{}, err
	}
	i := sort.Search(len(all), func(i int) bool { return all[i].ID >= id })
	if i < len(all) && all[i].ID == id {
		return all[i], nil
	}
	return aws.CatalogService{}, fmt.Errorf("service %q: %w", id, ErrNotFound)
}

// Status resolves a Set key from any catalog entry to its region statuses.
// An empty key means no region data and gives an empty status.
func Status(set string) (aws.RegionStatus, error) {
	if set == "" {
		return aws.RegionStatus{}, nil
	}
	table, err := sets.get(data.CatalogSetsManifest)
	if err != nil {
		return aws.RegionStatus{}, err
	}
	s, ok := table[set]
	if !ok {
		return aws.RegionStatus{}, fmt.Errorf("status %q: %w", set, ErrNotFound)
	}
	return s, nil
}

// ServiceAvailability returns where a service is available, planned and so on.
func ServiceAvailability(id string) (aws.RegionStatus, error) {
	s, err := Service(id)
	if err != nil {
		return aws.RegionStatus{}, err
	}
	return Status(s.Set)
}

// RegionServices lists service ids by their status in one region.
type RegionServices struct {
	Available    []string
	NotAvailable []string
	Planned      []string
	Planning     []string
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
		st, err := Status(s.Set)
		if err != nil {
			return RegionServices{}, err
		}
		switch st.Status(regionID) {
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

// Operation is one API operation of a service.
type Operation struct {
	Name string
	// Availability has data only when the Builder Center knows the operation.
	Availability aws.RegionStatus
}

// Operations returns a service's operations, sorted by name.
func Operations(serviceID string) ([]Operation, error) {
	all, err := operations.get(data.CatalogOperationsManifest)
	if err != nil {
		return nil, err
	}
	ops, ok := all[serviceID]
	if !ok {
		return nil, fmt.Errorf("service %q: %w", serviceID, ErrNotFound)
	}
	out := make([]Operation, 0, len(ops))
	for _, o := range ops {
		st, err := Status(o.Set)
		if err != nil {
			return nil, err
		}
		out = append(out, Operation{Name: o.Name, Availability: st})
	}
	return out, nil
}

// Offerings returns the Builder Center product entries. Each node's children
// are its features, and Service is the botocore ServiceId when one matched.
func Offerings() ([]aws.CatalogNode, error) { return offerings.get(data.CatalogOfferingsManifest) }

// CloudFormation returns the CloudFormation availability trees: service,
// resource type, then config and property nodes.
func CloudFormation() ([]aws.CatalogNode, error) { return cfn.get(data.CatalogCloudFormationManifest) }

// CloudFormationResource finds a node by its full id, such as
// "AWS::S3::Bucket".
func CloudFormationResource(id string) (aws.CatalogNode, error) {
	roots, err := CloudFormation()
	if err != nil {
		return aws.CatalogNode{}, err
	}
	if n, ok := find(roots, id); ok {
		return n, nil
	}
	return aws.CatalogNode{}, fmt.Errorf("resource %q: %w", id, ErrNotFound)
}

func find(nodes []aws.CatalogNode, id string) (aws.CatalogNode, bool) {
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
	return aws.CatalogNode{}, false
}
