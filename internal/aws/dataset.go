package aws

import "sort"

// Availability is the status of an entity in one region.
type Availability string

const (
	Available    Availability = "available"
	NotAvailable Availability = "not_available"
	Planned      Availability = "planned"
	Planning     Availability = "planning"
	// Unknown means no source has data. It is never the same as NotAvailable.
	Unknown Availability = "unknown"
)

// RegionStatus groups region ids by availability. A region in none of the
// lists is Unknown.
type RegionStatus struct {
	Available    []string `json:"available,omitempty"`
	NotAvailable []string `json:"notAvailable,omitempty"`
	Planned      []string `json:"planned,omitempty"`
	Planning     []string `json:"planning,omitempty"`
}

// Status returns the availability of one region.
func (s RegionStatus) Status(region string) Availability {
	for _, c := range []struct {
		list []string
		a    Availability
	}{{s.Available, Available}, {s.Planned, Planned}, {s.Planning, Planning}, {s.NotAvailable, NotAvailable}} {
		for _, r := range c.list {
			if r == region {
				return c.a
			}
		}
	}
	return Unknown
}

// IsEmpty reports whether no region has any status.
func (s RegionStatus) IsEmpty() bool {
	return len(s.Available)+len(s.NotAvailable)+len(s.Planned)+len(s.Planning) == 0
}

// SortedCopy returns the status with every list sorted and de-duplicated.
func (s RegionStatus) SortedCopy() RegionStatus {
	return RegionStatus{
		Available:    sortedUnique(s.Available),
		NotAvailable: sortedUnique(s.NotAvailable),
		Planned:      sortedUnique(s.Planned),
		Planning:     sortedUnique(s.Planning),
	}
}

func sortedUnique(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	n := 0
	for i, v := range out {
		if i == 0 || v != out[n-1] {
			out[n] = v
			n++
		}
	}
	return out[:n]
}

// The types below are the unified dataset: one record per partition, region
// and service, each holding what botocore and the Builder Center say about it.
// Availability fields hold a key into the availability table (empty means no
// region data at all).

// Partition is one AWS partition. Its regions are in the regions file.
type Partition struct {
	ID                   string `json:"id"`
	RegionRegex          string `json:"regionRegex"`
	DNSSuffix            string `json:"dnsSuffix"`
	DualStackDNSSuffix   string `json:"dualStackDnsSuffix"`
	ImplicitGlobalRegion string `json:"implicitGlobalRegion"`
}

// Region is one region, merged from botocore and the Builder Center.
// Capabilities is nil when the Builder Center has no data for the region,
// which is not the same as "unsupported".
type Region struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Partition string `json:"partition"`
	// Global marks pseudo regions such as aws-global.
	Global bool `json:"global,omitempty"`
	// Unreleased marks a region only the Builder Center knows so far.
	Unreleased bool `json:"unreleased,omitempty"`
	// Endpoints are the service keys botocore has an endpoint for in the region.
	Endpoints    []string            `json:"endpoints,omitempty"`
	Capabilities *RegionCapabilities `json:"capabilities,omitempty"`
}

// RegionCapabilities are the Builder Center region flags.
type RegionCapabilities struct {
	Status         string `json:"status"`
	CloudFormation bool   `json:"cloudFormation"`
	Features       bool   `json:"features"`
	Operations     bool   `json:"operations"`
}

// Service is one AWS service keyed by its botocore ServiceId, with SDK
// metadata, operations and merged regional availability.
type Service struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	EndpointPrefix   string   `json:"endpointPrefix"`
	APIVersion       string   `json:"apiVersion"`
	GlobalEndpoint   string   `json:"globalEndpoint,omitempty"`
	SignatureVersion string   `json:"signatureVersion,omitempty"`
	Protocol         string   `json:"protocol,omitempty"`
	JSONVersion      string   `json:"jsonVersion,omitempty"`
	TargetPrefix     string   `json:"targetPrefix,omitempty"`
	Offerings        []string `json:"offerings,omitempty"`
	Availability     string   `json:"availability,omitempty"`
	// Conflicts lists regions where botocore endpoints and the Builder
	// Center disagree. The Builder Center value is the one kept.
	Conflicts []string `json:"conflicts,omitempty"`
	// Operations maps each operation name to its availability key (empty when
	// the Builder Center does not know the operation).
	Operations map[string]string `json:"operations,omitempty"`
	// UnreleasedOperations are operations only the Builder Center lists so
	// far, with their availability keys.
	UnreleasedOperations map[string]string `json:"unreleasedOperations,omitempty"`
}

// Node is one entry of a tree: an offering and its features, or a
// CloudFormation service, resource type, config or property. For an offering
// Kind is the Builder Center type (SERVICE, SPECIALIZED, APPLICATION) and
// Service the botocore ServiceId it resolved to, if any.
type Node struct {
	Name         string `json:"name"`
	Kind         string `json:"kind,omitempty"`
	URL          string `json:"url,omitempty"`
	Service      string `json:"service,omitempty"`
	Availability string `json:"availability,omitempty"`
	Children     []Node `json:"children,omitempty"`
}

// Meta is provenance for the generated dataset.
type Meta struct {
	DataHash        string         `json:"dataHash"`
	GeneratedAt     string         `json:"generatedAt"`
	BotocoreVersion string         `json:"botocoreVersion"`
	Counts          map[string]int `json:"counts"`
	Unmapped        UnmappedReport `json:"unmapped"`
	NewRegions      []string       `json:"newRegions,omitempty"`
}

// UnmappedReport lists names no botocore key could be resolved for.
type UnmappedReport struct {
	SDKServices    []string `json:"sdkServices,omitempty"`
	Offerings      []string `json:"offerings,omitempty"`
	CloudFormation []string `json:"cloudFormation,omitempty"`
	Endpoints      []string `json:"endpoints,omitempty"`
}

// Dataset is everything the manifests hold.
type Dataset struct {
	Partitions     []Partition
	Regions        []Region
	Services       []Service
	Availability   map[string]RegionStatus
	Offerings      []Node
	CloudFormation []Node
	Meta           Meta
}
