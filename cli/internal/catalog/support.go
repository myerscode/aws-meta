package catalog

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/internal/aws"
)

// Overrides are hand-kept name mappings for names normalisation cannot
// resolve. Keys are the Builder Center or CloudFormation name, values are
// botocore ServiceIds.
type Overrides struct {
	// Services maps Builder Center marketing names (services-availability).
	Services map[string]string `json:"services"`
	// Related links a Builder Center product to a service without feeding
	// its region availability into that service ("Amazon RDS for MySQL" is
	// a part of RDS, not RDS itself).
	Related map[string]string `json:"related"`
	// SDKServices maps Builder Center SDK service ids (api-availability).
	SDKServices map[string]string `json:"sdkServices"`
	// Endpoints maps botocore endpoints.json service keys that no
	// EndpointPrefix matches, such as "data.iot".
	Endpoints map[string]string `json:"endpoints"`
	// CloudFormation maps "AWS::Service" ids.
	CloudFormation map[string]string `json:"cloudFormation"`
}

//go:embed overrides.json
var overridesJSON []byte

// DefaultOverrides returns the overrides shipped with the generator.
func DefaultOverrides() (Overrides, error) {
	var o Overrides
	if err := json.Unmarshal(overridesJSON, &o); err != nil {
		return Overrides{}, fmt.Errorf("parsing overrides.json: %w", err)
	}
	return o, nil
}

var (
	nonAlnum      = regexp.MustCompile(`[^a-z0-9]`)
	brandPrefix   = regexp.MustCompile(`^(amazon|aws)\s+`)
	parenthesised = regexp.MustCompile(`\(([^)]*)\)`)
)

// normalise lower-cases a name and drops brand prefixes and punctuation so
// "Amazon API Gateway" and "API Gateway" compare equal.
func normalise(s string) string {
	s = brandPrefix.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "")
	return nonAlnum.ReplaceAllString(s, "")
}

func parenthetical(s string) string {
	if m := parenthesised.FindStringSubmatch(s); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func stripParenthetical(s string) string {
	return strings.TrimSpace(parenthesised.ReplaceAllString(s, ""))
}

// statusMap holds one status per region. When sources disagree the more
// useful status wins: available, then planned, planning, not available.
type statusMap map[string]aws.Availability

var rank = map[aws.Availability]int{aws.Available: 4, aws.Planned: 3, aws.Planning: 2, aws.NotAvailable: 1}

func (s statusMap) set(region string, a aws.Availability) {
	if rank[a] > rank[s[region]] {
		s[region] = a
	}
}

func (s statusMap) add(it capabilities.Item) {
	for _, c := range []struct {
		refs []capabilities.RegionRef
		a    aws.Availability
	}{{it.Available, aws.Available}, {it.NotAvailable, aws.NotAvailable}, {it.Planned, aws.Planned}, {it.Planning, aws.Planning}} {
		for _, r := range c.refs {
			s.set(r.Name, c.a)
		}
	}
}

func (s statusMap) toStatus() aws.RegionStatus {
	var out aws.RegionStatus
	for r, a := range s {
		switch a {
		case aws.Available:
			out.Available = append(out.Available, r)
		case aws.NotAvailable:
			out.NotAvailable = append(out.NotAvailable, r)
		case aws.Planned:
			out.Planned = append(out.Planned, r)
		case aws.Planning:
			out.Planning = append(out.Planning, r)
		}
	}
	return out.SortedCopy()
}

func mergeStatusMaps(a, b statusMap) statusMap {
	out := statusMap{}
	for r, v := range a {
		out.set(r, v)
	}
	for r, v := range b {
		out.set(r, v)
	}
	return out
}

// setTable de-duplicates region statuses. Many thousands of operations share a
// few hundred distinct statuses, so entities store a short key instead. The
// key is a hash of the content, so adding one status never renumbers the rest
// and nightly diffs stay small.
type setTable struct {
	table map[string]aws.RegionStatus
}

func newSetTable() *setTable {
	return &setTable{table: map[string]aws.RegionStatus{}}
}

// id returns the key for a status. An empty status has the empty key.
func (t *setTable) id(s aws.RegionStatus) string {
	if s.IsEmpty() {
		return ""
	}
	s = s.SortedCopy()
	canonical := strings.Join(s.Available, ",") + "|" + strings.Join(s.NotAvailable, ",") + "|" +
		strings.Join(s.Planned, ",") + "|" + strings.Join(s.Planning, ",")
	sum := sha256.Sum256([]byte(canonical))
	full := hex.EncodeToString(sum[:])
	// Extend the key on the (unlikely) collision of two different statuses.
	for n := 8; n <= len(full); n += 2 {
		key := full[:n]
		if existing, ok := t.table[key]; !ok {
			t.table[key] = s
			return key
		} else if reflect.DeepEqual(existing, s) {
			return key
		}
	}
	return full
}

// tree merges items that share a key (name, or id for CloudFormation) into
// one node, combining their statuses and children.
type tree struct {
	name, kind, url string
	byID            bool
	status          statusMap
	kids            map[string]*tree
}

func newTree(it capabilities.Item, byID bool) *tree {
	t := &tree{byID: byID, status: statusMap{}, kids: map[string]*tree{}}
	t.name, t.kind, t.url = strings.TrimSpace(it.Name), it.Type, it.MarketingURL
	if byID {
		t.name = it.ID
	}
	return t
}

func (t *tree) absorb(it capabilities.Item, children map[string][]capabilities.Item) {
	t.status.add(it)
	if t.url == "" {
		t.url = it.MarketingURL
	}
	// A SERVICE kind outranks the others when duplicates disagree.
	if it.Type == "SERVICE" {
		t.kind = it.Type
	}
	for _, c := range children[it.ID] {
		key := strings.TrimSpace(c.Name)
		if t.byID {
			key = c.ID
		}
		kid, ok := t.kids[key]
		if !ok {
			kid = newTree(c, t.byID)
			t.kids[key] = kid
		}
		kid.absorb(c, children)
	}
}

func (t *tree) build(sets *setTable) aws.CatalogNode {
	n := aws.CatalogNode{Name: t.name, Kind: t.kind, URL: t.url, Set: sets.id(t.status.toStatus())}
	keys := make([]string, 0, len(t.kids))
	for k := range t.kids {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		n.Children = append(n.Children, t.kids[k].build(sets))
	}
	return n
}
