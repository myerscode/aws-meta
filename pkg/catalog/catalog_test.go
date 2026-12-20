package catalog

import (
	"errors"
	"reflect"
	"testing"
	"testing/fstest"

	"github.com/myerscode/aws-meta/internal/aws"
	"github.com/myerscode/aws-meta/pkg/data"
)

// fixture is a tiny catalog: Gerald has availability, Rupert
// has no region data, and every availability key points into the availability table.
var fixture = fstest.MapFS{
	"manifests/availability.json": {Data: []byte(`{
		"aa": {"available": ["eu-west-2"], "planned": ["eu-west-3"]},
		"bb": {"notAvailable": ["eu-west-2"]}
	}`)},
	"manifests/regions.json": {Data: []byte(`[
		{"id": "aws-global", "name": "aws global region", "partition": "aws", "global": true},
		{"id": "eu-west-2", "name": "Europe (London)", "partition": "aws", "endpoints": ["gerald"]},
		{"id": "eu-west-3", "name": "Europe (Paris)", "partition": "aws"},
		{"id": "cn-north-1", "name": "China (Beijing)", "partition": "aws-cn"}
	]`)},
	"manifests/services.json": {Data: []byte(`[
		{"id": "Gerald", "name": "AWS Gerald", "endpointPrefix": "gerald", "apiVersion": "2026-01-01", "availability": "aa",
		 "operations": {"ListArthur": "", "SendRupert": "aa"}},
		{"id": "Rupert", "name": "Amazon Rupert", "endpointPrefix": "rupert", "apiVersion": "2026-01-01"}
	]`)},
	"manifests/offerings.json": {Data: []byte(`[
		{"name": "Gerald Cloud", "kind": "SERVICE", "service": "Gerald", "availability": "aa",
		 "children": [{"name": "Dead Letters", "availability": "bb"}]}
	]`)},
	"manifests/cloudformation.json": {Data: []byte(`[
		{"name": "AWS::Gerald", "kind": "Service", "service": "Gerald", "availability": "aa", "children": [
			{"name": "AWS::Gerald::Queue", "kind": "type", "availability": "aa", "children": [
				{"name": "AWS::Gerald::Queue::Mode::FIFO", "kind": "config", "availability": "bb"}]}]}
	]`)},
	"manifests/meta.json": {Data: []byte(`{
		"dataHash": "abc", "generatedAt": "2026-12-01T10:00:00Z", "botocoreVersion": "1.2.3",
		"counts": {}, "unmapped": {}
	}`)},
}

// useFixture points the package at fx for one test.
func useFixture(t *testing.T, fx fstest.MapFS) {
	t.Helper()
	saved := current
	current = &store{reader: data.Reader{FS: fx}}
	t.Cleanup(func() { current = saved })
}

func TestServiceResolvesAvailabilityAndKeepsSDKMetadata(t *testing.T) {
	useFixture(t, fixture)

	svc, err := Service("Gerald")
	if err != nil {
		t.Fatal(err)
	}
	if svc.EndpointPrefix != "gerald" || svc.Name != "AWS Gerald" {
		t.Fatalf("SDK metadata lost: %+v", svc)
	}
	if svc.Availability.Status("eu-west-2") != aws.Available || svc.Availability.Status("eu-west-3") != aws.Planned {
		t.Fatalf("availability = %+v", svc.Availability)
	}
	if !reflect.DeepEqual(svc.Offerings, []string{"Gerald Cloud"}) {
		t.Fatalf("offerings = %v", svc.Offerings)
	}
}

func TestServiceOfferingsAreDerivedFromTheOfferingLinks(t *testing.T) {
	useFixture(t, fixture)

	rupert, err := Service("Rupert")
	if err != nil {
		t.Fatal(err)
	}
	if len(rupert.Offerings) != 0 {
		t.Fatalf("Rupert has no linked offering, got %v", rupert.Offerings)
	}
}

func TestRegionWithNoDataIsUnknownNotUnavailable(t *testing.T) {
	useFixture(t, fixture)

	st, err := ServiceAvailability("Gerald")
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Status("cn-north-1"); got != aws.Unknown {
		t.Fatalf("cn-north-1 = %s, want unknown", got)
	}
	rupert, err := ServiceAvailability("Rupert")
	if err != nil || !rupert.IsEmpty() {
		t.Fatalf("a service with no data must have an empty availability: %+v, %v", rupert, err)
	}
}

func TestServicesInRegionGroupsByStatusAndSkipsUnknown(t *testing.T) {
	useFixture(t, fixture)

	london, err := ServicesInRegion("eu-west-2")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(london.Available, []string{"Gerald"}) || len(london.Planned) != 0 {
		t.Fatalf("london = %+v", london)
	}
	paris, _ := ServicesInRegion("eu-west-3")
	if !reflect.DeepEqual(paris.Planned, []string{"Gerald"}) {
		t.Fatalf("paris = %+v", paris)
	}
	beijing, _ := ServicesInRegion("cn-north-1")
	if len(beijing.Available)+len(beijing.NotAvailable)+len(beijing.Planned)+len(beijing.Planning) != 0 {
		t.Fatalf("a region with no data must list nothing: %+v", beijing)
	}
}

func TestOperationsKeepUnknownAvailabilityEmpty(t *testing.T) {
	useFixture(t, fixture)

	ops, err := Operations("Gerald")
	if err != nil {
		t.Fatal(err)
	}
	if len(ops) != 2 || !ops[0].Availability.IsEmpty() || ops[1].Availability.Status("eu-west-2") != aws.Available {
		t.Fatalf("ops = %+v", ops)
	}
}

func TestOfferingsAndCloudFormationResolveNestedAvailability(t *testing.T) {
	useFixture(t, fixture)

	offerings, err := Offerings()
	if err != nil {
		t.Fatal(err)
	}
	if offerings[0].Service != "Gerald" || offerings[0].Children[0].Availability.Status("eu-west-2") != aws.NotAvailable {
		t.Fatalf("offerings = %+v", offerings)
	}

	fifo, err := CloudFormationResource("AWS::Gerald::Queue::Mode::FIFO")
	if err != nil {
		t.Fatal(err)
	}
	if fifo.Kind != "config" || fifo.Availability.Status("eu-west-2") != aws.NotAvailable {
		t.Fatalf("fifo = %+v", fifo)
	}
	queue, _ := CloudFormationResource("AWS::Gerald::Queue")
	if len(queue.Children) != 1 {
		t.Fatalf("queue = %+v", queue)
	}
}

func TestRegionsExposePseudoRegionsAndOtherPartitions(t *testing.T) {
	useFixture(t, fixture)

	global, err := Region("aws-global")
	if err != nil || !global.Global {
		t.Fatalf("aws-global = %+v, %v", global, err)
	}
	if beijing, _ := Region("cn-north-1"); beijing.Partition != "aws-cn" || beijing.Global {
		t.Fatalf("cn-north-1 = %+v", beijing)
	}
}

func TestMissingIDsReturnNotFound(t *testing.T) {
	useFixture(t, fixture)

	if _, err := Service("Arthur"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Service err = %v", err)
	}
	if _, err := Region("rupert-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Region err = %v", err)
	}
	if _, err := Operations("Arthur"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Operations err = %v", err)
	}
	if _, err := ServicesInRegion("rupert-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ServicesInRegion err = %v", err)
	}
	if _, err := CloudFormationResource("AWS::Arthur::Queue"); !errors.Is(err, ErrNotFound) {
		t.Errorf("CloudFormationResource err = %v", err)
	}
}

func TestDanglingStatusKeyIsAnError(t *testing.T) {
	broken := fstest.MapFS{}
	for k, v := range fixture {
		broken[k] = v
	}
	broken["manifests/availability.json"] = &fstest.MapFile{Data: []byte(`{"bb": {}}`)}
	useFixture(t, broken)

	if _, err := Service("Gerald"); err == nil {
		t.Fatal("an availability key missing from the table must not be silently ignored")
	}
}

func TestProvenance(t *testing.T) {
	useFixture(t, fixture)

	if v, err := DataVersion(); err != nil || v != "1.2.3" {
		t.Fatalf("DataVersion = %q, %v", v, err)
	}
	if at, err := GeneratedAt(); err != nil || at.Year() != 2026 {
		t.Fatalf("GeneratedAt = %v, %v", at, err)
	}
}

// The embedded data must be internally consistent whatever AWS publishes.
func TestEmbeddedCatalogIsConsistent(t *testing.T) {
	services, err := Services()
	if err != nil {
		t.Fatalf("services (this fails on a dangling status key): %v", err)
	}
	seen := map[string]bool{}
	for _, s := range services {
		if seen[s.ID] {
			t.Errorf("service %s appears twice", s.ID)
		}
		seen[s.ID] = true
		if _, err := Operations(s.ID); err != nil {
			t.Errorf("operations of %s: %v", s.ID, err)
		}
	}
	for name, load := range map[string]func() ([]Node, error){"offerings": Offerings, "cloudformation": CloudFormation} {
		if _, err := load(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestEmbeddedCatalogExposesEveryBotocorePartition(t *testing.T) {
	partitions, err := data.PartitionManifest()
	if err != nil {
		t.Fatal(err)
	}
	regions, err := Regions()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, r := range regions {
		have[r.Partition] = true
	}
	for _, p := range partitions {
		if !have[p.ID] {
			t.Errorf("partition %s is missing from the catalog", p.ID)
		}
	}
}

func TestEmbeddedCatalogNeverClaimsNotAvailableWhereNoSourceCovers(t *testing.T) {
	// Regions with no source data stay unknown: no service may list a region as
	// not available unless the Builder Center said so, and it only covers some partitions.
	regions, _ := Regions()
	covered := map[string]bool{}
	for _, r := range regions {
		if r.Capabilities != nil {
			covered[r.ID] = true
		}
	}
	services, _ := Services()
	for _, s := range services {
		for _, region := range s.Availability.NotAvailable {
			if !covered[region] {
				t.Errorf("%s is marked not available in %s, which the Builder Center does not cover", s.ID, region)
			}
		}
	}
}
