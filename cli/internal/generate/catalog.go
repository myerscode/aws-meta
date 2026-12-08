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
)

// Guard thresholds. A night that breaks one fails instead of overwriting good
// data with a bad crawl.
const (
	// maxDrop is the largest fall in any entity count versus the committed catalog.
	maxDrop = 0.05
	// maxUnmappedSDK is the largest share of SDK services allowed to be unresolved.
	maxUnmappedSDK = 0.02
)

// Catalog manifest names.
const (
	catalogRegions    = "catalog.regions.json"
	catalogServices   = "catalog.services.json"
	catalogOfferings  = "catalog.offerings.json"
	catalogOperations = "catalog.operations.json"
	catalogCFN        = "catalog.cloudformation.json"
	catalogSets       = "catalog.sets.json"
	catalogMeta       = "catalog.meta.json"
)

// Catalog merges botocore output with the Builder Center capabilities.
type Catalog struct {
	OutputDir string
	Client    *capabilities.Client
	Now       func() time.Time
}

// Generate crawls the capabilities, merges them with the botocore data and
// writes the catalog manifests. Nothing is written if the crawl fails or a
// guard trips, so a bad night never replaces good data.
func (c Catalog) Generate(ctx context.Context, botocoreVersion string, partitions aws.PartitionSchemas, services aws.ServiceSchemas, endpoints aws.RegionSchemas) error {
	overrides, err := catalog.DefaultOverrides()
	if err != nil {
		return err
	}
	snapshot, err := c.Client.Fetch(ctx)
	if err != nil {
		return fmt.Errorf("crawling capabilities: %w", err)
	}

	out := catalog.Merge(catalog.Input{
		Partitions: partitions, Services: services, Endpoints: endpoints,
		Capabilities: snapshot, Overrides: overrides,
	})

	files := map[string]any{
		catalogRegions:    out.Regions,
		catalogServices:   out.Services,
		catalogOfferings:  out.Offerings,
		catalogOperations: out.Operations,
		catalogCFN:        out.CFN,
		catalogSets:       out.Sets,
	}
	encoded := map[string][]byte{}
	hash := sha256.New()
	for _, name := range sortedNames(files) {
		b, err := json.Marshal(files[name])
		if err != nil {
			return fmt.Errorf("encoding %s: %w", name, err)
		}
		encoded[name] = b
		hash.Write([]byte(name))
		hash.Write(b)
	}

	counts := countsOf(out)
	previous := c.previous()
	if err := checkGuards(previous, out, counts, sdkServiceCount(snapshot)); err != nil {
		return err
	}

	meta := aws.CatalogMeta{
		DataHash:        hex.EncodeToString(hash.Sum(nil)),
		BotocoreVersion: botocoreVersion,
		Counts:          counts,
		Unmapped:        out.Unmapped,
		NewRegions:      out.NewRegions,
	}
	// Keep the old timestamp while the data is unchanged, so quiet nights
	// produce no diff.
	if previous.meta != nil && previous.meta.DataHash == meta.DataHash {
		meta.GeneratedAt = previous.meta.GeneratedAt
	} else {
		meta.GeneratedAt = c.now().UTC().Format(time.RFC3339)
	}

	for name, b := range encoded {
		if err := writeManifest(c.OutputDir, name, b); err != nil {
			return err
		}
	}
	return SaveManifestFile(c.OutputDir, meta, catalogMeta)
}

func (c Catalog) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func writeManifest(dir, name string, b []byte) error {
	path := filepath.Join(dir, "pkg", "data", "manifests", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func sortedNames(m map[string]any) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func countsOf(out catalog.Output) map[string]int {
	ops := 0
	for _, o := range out.Operations {
		ops += len(o)
	}
	return map[string]int{
		"regions":        len(out.Regions),
		"services":       len(out.Services),
		"offerings":      len(out.Offerings),
		"operations":     ops,
		"cloudformation": countNodes(out.CFN),
	}
}

func countNodes(nodes []aws.CatalogNode) int {
	n := len(nodes)
	for _, c := range nodes {
		n += countNodes(c.Children)
	}
	return n
}

type previousCatalog struct {
	meta    *aws.CatalogMeta
	regions map[string]bool
}

// previous reads the committed catalog. A missing catalog (first run) is fine.
func (c Catalog) previous() previousCatalog {
	p := previousCatalog{regions: map[string]bool{}}
	dir := filepath.Join(c.OutputDir, "pkg", "data", "manifests")
	if b, err := os.ReadFile(filepath.Join(dir, catalogMeta)); err == nil {
		var m aws.CatalogMeta
		if json.Unmarshal(b, &m) == nil {
			p.meta = &m
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, catalogRegions)); err == nil {
		var regions []aws.CatalogRegion
		if json.Unmarshal(b, &regions) == nil {
			for _, r := range regions {
				p.regions[r.ID] = true
			}
		}
	}
	return p
}

// checkGuards rejects a merge that lost data compared with the committed catalog.
func checkGuards(prev previousCatalog, out catalog.Output, counts map[string]int, sdkServices int) error {
	var problems []string
	if prev.meta != nil {
		for key, old := range prev.meta.Counts {
			if old > 0 && float64(counts[key]) < float64(old)*(1-maxDrop) {
				problems = append(problems, fmt.Sprintf("%s fell from %d to %d (more than %.0f%%)", key, old, counts[key], maxDrop*100))
			}
		}
	}
	now := map[string]bool{}
	for _, r := range out.Regions {
		now[r.ID] = true
	}
	for id := range prev.regions {
		if !now[id] {
			problems = append(problems, fmt.Sprintf("region %s disappeared", id))
		}
	}
	if sdkServices > 0 && float64(len(out.Unmapped.SDKServices))/float64(sdkServices) > maxUnmappedSDK {
		problems = append(problems, fmt.Sprintf("%d of %d SDK services could not be mapped (limit %.0f%%)", len(out.Unmapped.SDKServices), sdkServices, maxUnmappedSDK*100))
	}
	if len(problems) == 0 {
		return nil
	}
	sort.Strings(problems)
	return fmt.Errorf("catalog guard failed, keeping the committed catalog: %v", problems)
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
