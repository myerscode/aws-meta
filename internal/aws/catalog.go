package aws

import (
	"encoding/json"
	"sort"
)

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

// CatalogRegion is one region, merged from botocore partitions and the
// Builder Center regions list. Capabilities is nil when the Builder Center
// has no data for the region, which is not the same as "unsupported".
type CatalogRegion struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Partition    string              `json:"partition"`
	Global       bool                `json:"global,omitempty"`
	Capabilities *RegionCapabilities `json:"capabilities,omitempty"`
}

// RegionCapabilities are the Builder Center region flags.
type RegionCapabilities struct {
	Status         string `json:"status"`
	CloudFormation bool   `json:"cloudFormation"`
	Features       bool   `json:"features"`
	Operations     bool   `json:"operations"`
}

// CatalogService is one AWS service keyed by its botocore ServiceId, with
// SDK metadata and merged regional availability. Set is a key into the sets
// table (empty means no region data at all). Operations live in CatalogOperations.
type CatalogService struct {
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
	Set              string   `json:"set,omitempty"`
	// Conflicts lists regions where botocore endpoints and the Builder
	// Center disagree. The Builder Center value is the one kept in Set.
	Conflicts []string `json:"conflicts,omitempty"`
}

// CatalogNode is one entry of a tree: an offering feature, or a
// CloudFormation service, resource type, config or property.
type CatalogNode struct {
	Name     string        `json:"name"`
	Kind     string        `json:"kind,omitempty"`
	URL      string        `json:"url,omitempty"`
	Service  string        `json:"service,omitempty"`
	Set      string        `json:"set,omitempty"`
	Children []CatalogNode `json:"children,omitempty"`
}

// Offerings are CatalogNodes with Kind set to the Builder Center type
// (SERVICE, SPECIALIZED, APPLICATION). Service is the botocore ServiceId when
// it could be resolved, otherwise empty. Features are the children.

// CatalogOperation is a service operation. An empty Set means no region data.
type CatalogOperation struct {
	Name string
	Set  string
}

// MarshalJSON writes the operation as a [name, set] pair.
func (o CatalogOperation) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{o.Name, o.Set})
}

// UnmarshalJSON reads a [name, set] pair.
func (o *CatalogOperation) UnmarshalJSON(b []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(b, &pair); err != nil {
		return err
	}
	if err := json.Unmarshal(pair[0], &o.Name); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &o.Set)
}

// CatalogOperations maps ServiceId to its operations, sorted by name. On disk
// each operation is a [name, set] pair to keep the manifest small.
type CatalogOperations map[string][]CatalogOperation

// CatalogMeta is provenance for the generated catalog.
type CatalogMeta struct {
	DataHash        string         `json:"dataHash"`
	GeneratedAt     string         `json:"generatedAt"`
	BotocoreVersion string         `json:"botocoreVersion"`
	Stale           bool           `json:"stale,omitempty"`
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
