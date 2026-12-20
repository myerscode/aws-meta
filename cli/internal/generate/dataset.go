package generate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/cli/internal/catalog"
	"github.com/myerscode/aws-meta/internal/aws"
	"github.com/myerscode/aws-meta/pkg/data"
)

// Guard thresholds. A night that breaks one fails instead of overwriting good
// data with a bad crawl.
const (
	// maxDrop is the largest fall in any entity count versus the committed dataset.
	maxDrop = 0.05
	// maxUnmappedSDK is the largest share of SDK services allowed to be unresolved.
	maxUnmappedSDK = 0.02
)

// Dataset builds the unified manifests from botocore and the Builder Center
// capabilities and upserts them into the files already on disk.
type Dataset struct {
	OutputDir string
	Client    *capabilities.Client
	Now       func() time.Time
	// SkipCapabilities leaves the Builder Center crawl out. botocore data is
	// still upserted, and everything the Builder Center supplied is kept.
	SkipCapabilities bool
}

// Generate merges the botocore data with a fresh capabilities crawl and writes
// the manifests. Nothing is written if the crawl fails or a guard trips, so a
// bad night never replaces good data.
func (d Dataset) Generate(ctx context.Context, botocoreVersion string, partitions aws.PartitionSchemas, services aws.ServiceSchemas, endpoints aws.RegionSchemas) error {
	overrides, err := catalog.DefaultOverrides()
	if err != nil {
		return err
	}
	existing, err := data.Reader{FS: os.DirFS(filepath.Join(d.OutputDir, "pkg", "data"))}.Dataset()
	if err != nil {
		return fmt.Errorf("reading the existing dataset: %w", err)
	}

	var snapshot capabilities.Snapshot
	if !d.SkipCapabilities {
		if snapshot, err = d.Client.Fetch(ctx); err != nil {
			return fmt.Errorf("crawling capabilities: %w", err)
		}
	}

	merged := catalog.Merge(catalog.Input{
		Partitions: partitions, Services: services, Endpoints: endpoints,
		Capabilities: snapshot, Overrides: overrides,
	})
	next := upsert(existing, merged, !d.SkipCapabilities)
	next.Meta.Counts = countsOf(next)
	if err := checkGuards(existing, next, sdkServiceCount(snapshot)); err != nil {
		return err
	}

	files, err := encode(next)
	if err != nil {
		return err
	}
	hash := sha256.New()
	for _, name := range sortedFileNames(files) {
		hash.Write([]byte(name))
		hash.Write(files[name])
	}
	next.Meta.DataHash = hex.EncodeToString(hash.Sum(nil))
	next.Meta.BotocoreVersion = botocoreVersion
	// Keep the old timestamp while the data is unchanged, so quiet nights
	// produce no diff.
	if existing.Meta.DataHash == next.Meta.DataHash && existing.Meta.GeneratedAt != "" {
		next.Meta.GeneratedAt = existing.Meta.GeneratedAt
	} else {
		next.Meta.GeneratedAt = d.now().UTC().Format(time.RFC3339)
	}
	if files[data.MetaFile], err = marshal(next.Meta); err != nil {
		return err
	}
	return d.write(files)
}

// upsert combines what is on disk with a fresh merge, keyed by id, so records
// update in place and new ones are inserted. With a capabilities crawl the
// merge is complete and replaces the old records. Without one, botocore owns
// the SDK fields and everything the Builder Center supplied is carried over.
func upsert(existing aws.Dataset, merged catalog.Output, crawled bool) aws.Dataset {
	next := aws.Dataset{
		Partitions:     merged.Partitions,
		Regions:        merged.Regions,
		Services:       merged.Services,
		Availability:   merged.Availability,
		Offerings:      merged.Offerings,
		CloudFormation: merged.CFN,
		Meta:           aws.Meta{Unmapped: merged.Unmapped, NewRegions: merged.NewRegions},
	}
	if !crawled {
		next = carryOverCapabilities(existing, next)
	}
	next.Availability = pruneAvailability(next)
	return next
}

func carryOverCapabilities(existing, next aws.Dataset) aws.Dataset {
	oldRegions := map[string]aws.Region{}
	for _, r := range existing.Regions {
		oldRegions[r.ID] = r
	}
	seen := map[string]bool{}
	for i, r := range next.Regions {
		seen[r.ID] = true
		next.Regions[i].Capabilities = oldRegions[r.ID].Capabilities
	}
	for _, r := range existing.Regions {
		if r.Unreleased && !seen[r.ID] {
			next.Regions = append(next.Regions, r)
		}
	}
	sort.Slice(next.Regions, func(i, j int) bool {
		if next.Regions[i].Partition != next.Regions[j].Partition {
			return next.Regions[i].Partition < next.Regions[j].Partition
		}
		return next.Regions[i].ID < next.Regions[j].ID
	})

	oldServices := map[string]aws.Service{}
	for _, s := range existing.Services {
		oldServices[s.ID] = s
	}
	for i, s := range next.Services {
		old, ok := oldServices[s.ID]
		if !ok {
			continue // a new service keeps the endpoint-only availability
		}
		next.Services[i].Offerings = old.Offerings
		next.Services[i].Availability = old.Availability
		next.Services[i].Conflicts = old.Conflicts
		// An operation keeps the availability it had, whether it was listed
		// as SDK or unreleased; one that now ships moves to the SDK list.
		known := func(op string) string {
			if key, ok := old.Operations[op]; ok {
				return key
			}
			return old.UnreleasedOperations[op]
		}
		for op := range s.Operations {
			next.Services[i].Operations[op] = known(op)
		}
		next.Services[i].UnreleasedOperations = nil
		for op := range old.UnreleasedOperations {
			if _, shipped := s.Operations[op]; !shipped {
				if next.Services[i].UnreleasedOperations == nil {
					next.Services[i].UnreleasedOperations = map[string]string{}
				}
				next.Services[i].UnreleasedOperations[op] = old.UnreleasedOperations[op]
			}
		}
	}

	merged := map[string]aws.RegionStatus{}
	for k, v := range next.Availability {
		merged[k] = v
	}
	for k, v := range existing.Availability {
		merged[k] = v // keys are content hashes, so equal keys hold equal statuses
	}
	next.Availability = merged
	next.Offerings = existing.Offerings
	next.CloudFormation = existing.CloudFormation
	next.Meta.Unmapped.SDKServices = existing.Meta.Unmapped.SDKServices
	next.Meta.Unmapped.Offerings = existing.Meta.Unmapped.Offerings
	next.Meta.Unmapped.CloudFormation = existing.Meta.Unmapped.CloudFormation
	next.Meta.NewRegions = existing.Meta.NewRegions
	return next
}

// pruneAvailability keeps only the statuses something still refers to.
func pruneAvailability(d aws.Dataset) map[string]aws.RegionStatus {
	used := map[string]bool{}
	var walk func([]aws.Node)
	walk = func(nodes []aws.Node) {
		for _, n := range nodes {
			used[n.Availability] = true
			walk(n.Children)
		}
	}
	walk(d.Offerings)
	walk(d.CloudFormation)
	for _, s := range d.Services {
		used[s.Availability] = true
		for _, key := range s.Operations {
			used[key] = true
		}
		for _, key := range s.UnreleasedOperations {
			used[key] = true
		}
	}
	out := map[string]aws.RegionStatus{}
	for key := range used {
		if status, ok := d.Availability[key]; ok && key != "" {
			out[key] = status
		}
	}
	return out
}

// encode pretty-prints every manifest the way the botocore archives are.
func encode(d aws.Dataset) (map[string][]byte, error) {
	out := map[string][]byte{}
	for name, v := range map[string]any{
		data.PartitionsFile:     d.Partitions,
		data.RegionsFile:        d.Regions,
		data.ServicesFile:       d.Services,
		data.AvailabilityFile:   d.Availability,
		data.OfferingsFile:      d.Offerings,
		data.CloudFormationFile: d.CloudFormation,
	} {
		b, err := marshal(v)
		if err != nil {
			return nil, fmt.Errorf("encoding %s: %w", name, err)
		}
		out[name] = b
	}
	return out, nil
}

func marshal(v any) ([]byte, error) { return json.MarshalIndent(v, "", " ") }

func sortedFileNames(m map[string][]byte) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// write stages every file first, then renames them into place, so a failure
// part-way never leaves a mix of old and new manifests. The availability table
// goes last: it is the file the others point into.
func (d Dataset) write(files map[string][]byte) error {
	dir := filepath.Join(d.OutputDir, filepath.FromSlash(data.Dir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	order := []string{}
	for name := range files {
		if name != data.AvailabilityFile {
			order = append(order, name)
		}
	}
	sort.Strings(order)
	order = append(order, data.AvailabilityFile)

	var staged []string
	defer func() {
		for _, tmp := range staged {
			_ = os.Remove(tmp) // only leftovers of a failed run remain
		}
	}()
	for _, name := range order {
		tmp := filepath.Join(dir, name+".tmp")
		if err := os.WriteFile(tmp, files[name], 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
		staged = append(staged, tmp)
	}
	for _, name := range order {
		if err := os.Rename(filepath.Join(dir, name+".tmp"), filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("installing %s: %w", name, err)
		}
	}
	return nil
}

func (d Dataset) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func countsOf(d aws.Dataset) map[string]int {
	ops := 0
	for _, s := range d.Services {
		ops += len(s.Operations) + len(s.UnreleasedOperations)
	}
	return map[string]int{
		"regions":        len(d.Regions),
		"services":       len(d.Services),
		"offerings":      len(d.Offerings),
		"operations":     ops,
		"cloudformation": countNodes(d.CloudFormation),
	}
}

func countNodes(nodes []aws.Node) int {
	n := len(nodes)
	for _, c := range nodes {
		n += countNodes(c.Children)
	}
	return n
}

// checkGuards rejects a result that lost data compared with the dataset on disk.
func checkGuards(prev, next aws.Dataset, sdkServices int) error {
	var problems []string
	for key, old := range prev.Meta.Counts {
		if old > 0 && float64(next.Meta.Counts[key]) < float64(old)*(1-maxDrop) {
			problems = append(problems, fmt.Sprintf("%s fell from %d to %d (more than %.0f%%)", key, old, next.Meta.Counts[key], maxDrop*100))
		}
	}
	now := map[string]bool{}
	for _, r := range next.Regions {
		now[r.ID] = true
	}
	for _, r := range prev.Regions {
		if !now[r.ID] {
			problems = append(problems, fmt.Sprintf("region %s disappeared", r.ID))
		}
	}
	if sdkServices > 0 && float64(len(next.Meta.Unmapped.SDKServices))/float64(sdkServices) > maxUnmappedSDK {
		problems = append(problems, fmt.Sprintf("%d of %d SDK services could not be mapped (limit %.0f%%)", len(next.Meta.Unmapped.SDKServices), sdkServices, maxUnmappedSDK*100))
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("dataset guard failed, keeping the committed dataset: %v", problems)
}

// sdkServiceCount is how many SDK services the Builder Center listed.
func sdkServiceCount(s capabilities.Snapshot) int {
	n := 0
	for _, it := range s.API {
		if it.Type == "SdkService" {
			n++
		}
	}
	return n
}
