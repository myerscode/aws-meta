package catalog

import (
	"reflect"
	"testing"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/internal/aws"
	"github.com/myerscode/aws-meta/pkg/data"
)

func refs(names ...string) []capabilities.RegionRef {
	out := []capabilities.RegionRef{}
	for _, n := range names {
		out = append(out, capabilities.RegionRef{Name: n})
	}
	return out
}

// fixture: one service ("Rupert Queue", endpoint prefix "rupert") in two
// partitions, plus a Builder Center view that disagrees on one region.
func fixture() Input {
	return Input{
		Partitions: aws.PartitionSchemas{
			{ID: "aws", Regions: []aws.PartitionRegion{{RegionId: "eu-west-2", RegionName: "Europe (London)"}, {RegionId: "aws-global", RegionName: "aws global region"}}},
			{ID: "aws-cn", Regions: []aws.PartitionRegion{{RegionId: "cn-north-1", RegionName: "China (Beijing)"}}},
		},
		Services: aws.ServiceSchemas{
			"Rupert Queue": {ServiceId: "Rupert Queue", ServiceFullName: "Amazon Rupert Queue Service", EndpointPrefix: "rupert", Operations: []string{"SendGerald", "ListArthur"}},
			"Gerald":       {ServiceId: "Gerald", ServiceFullName: "AWS Gerald", EndpointPrefix: "gerald"},
		},
		Endpoints: aws.RegionSchemas{
			{PartitionID: "aws", Regions: []aws.RegionSummary{
				{RegionName: "eu-west-2", Services: []string{"rupert", "gerald"}},
				{RegionName: "us-east-1", Services: []string{"rupert", "unknown-key"}},
			}},
			{PartitionID: "aws-cn", Regions: []aws.RegionSummary{{RegionName: "cn-north-1", Services: []string{"rupert"}}}},
		},
		Capabilities: capabilities.Snapshot{
			Regions: []capabilities.Region{
				{RegionName: "eu-west-2", LongName: "Europe (London)", Partition: "aws", AvailabilityStatus: "GA", Operation: true},
				{RegionName: "eu-future-1", LongName: "Europe (Future)", Partition: "aws", AvailabilityStatus: "GA"},
			},
			Services: []capabilities.Item{
				{ID: "1", Name: "Amazon Rupert Queue Service", Type: "SERVICE", Available: refs("eu-west-2"), NotAvailable: refs("us-east-1")},
				// Same product listed twice under different ids: must become one entry.
				{ID: "2", Name: "Amazon Rupert Queue Service", Type: "SERVICE", Planned: refs("eu-future-1")},
				{ID: "3", Name: "Dead Letters", Type: "FEATURE", ParentID: "1", Available: refs("eu-west-2")},
				{ID: "4", Name: "Dead Letters", Type: "FEATURE", ParentID: "2", Planned: refs("eu-future-1")},
				{ID: "5", Name: "Arthur Analytics", Type: "SPECIALIZED", Available: refs("eu-west-2")},
			},
			API: []capabilities.Item{
				{ID: "Rupert Queue", Name: "Rupert Queue", Type: "SdkService"},
				{ID: "Rupert Queue+SendGerald", Name: "SendGerald", Type: "Operation", ParentID: "Rupert Queue", Available: refs("eu-west-2"), NotAvailable: refs("us-east-1")},
				{ID: "Rupert Queue+NewArthur", Name: "NewArthur", Type: "Operation", ParentID: "Rupert Queue", Planning: refs("eu-west-2")},
				{ID: "Removed Service", Name: "Removed Service", Type: "SdkService"},
			},
			CloudFormation: []capabilities.Item{
				{ID: "AWS::RupertQueue", Name: "RupertQueue", Type: "Service", Available: refs("eu-west-2")},
				{ID: "AWS::RupertQueue::Queue", Name: "Queue", Type: "type", ParentID: "AWS::RupertQueue", Available: refs("eu-west-2")},
				{ID: "AWS::Nobody", Name: "Nobody", Type: "Service"},
			},
		},
	}
}

func service(t *testing.T, out Output, id string) aws.CatalogService {
	t.Helper()
	for _, s := range out.Services {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("service %q missing", id)
	return aws.CatalogService{}
}

func TestEachServiceAppearsOnce(t *testing.T) {
	out := Merge(fixture())

	seen := map[string]int{}
	for _, s := range out.Services {
		seen[s.ID]++
	}
	if seen["Rupert Queue"] != 1 || seen["Gerald"] != 1 {
		t.Fatalf("services = %v", seen)
	}
}

func TestDuplicateOfferingsMergeWithCombinedStatusAndFeatures(t *testing.T) {
	out := Merge(fixture())

	var rupert []aws.CatalogNode
	for _, o := range out.Offerings {
		if o.Name == "Amazon Rupert Queue Service" {
			rupert = append(rupert, o)
		}
	}
	if len(rupert) != 1 {
		t.Fatalf("offerings named Rupert = %d, want 1", len(rupert))
	}
	st := out.Sets[rupert[0].Set]
	if st.Status("eu-west-2") != aws.Available || st.Status("eu-future-1") != aws.Planned {
		t.Fatalf("combined status = %+v", st)
	}
	if len(rupert[0].Children) != 1 || rupert[0].Children[0].Name != "Dead Letters" {
		t.Fatalf("features = %+v", rupert[0].Children)
	}
	if rupert[0].Service != "Rupert Queue" {
		t.Fatalf("offering was not linked to its service: %q", rupert[0].Service)
	}
}

func TestBuilderCenterWinsAndDisagreementIsAConflict(t *testing.T) {
	out := Merge(fixture())

	svc := service(t, out, "Rupert Queue")
	st := out.Sets[svc.Set]
	// The Builder Center says not available; botocore has an endpoint there.
	if st.Status("us-east-1") != aws.NotAvailable {
		t.Fatalf("us-east-1 = %s, want not_available", st.Status("us-east-1"))
	}
	if !reflect.DeepEqual(svc.Conflicts, []string{"us-east-1"}) {
		t.Fatalf("conflicts = %v", svc.Conflicts)
	}
}

func TestBotocoreFillsRegionsTheBuilderCenterDoesNotCover(t *testing.T) {
	out := Merge(fixture())

	st := out.Sets[service(t, out, "Rupert Queue").Set]
	if st.Status("cn-north-1") != aws.Available {
		t.Fatalf("cn-north-1 = %s, want available from the endpoint", st.Status("cn-north-1"))
	}
	if got := st.Status("cn-northwest-1"); got != aws.Unknown {
		t.Fatalf("a region with no data = %s, want unknown and never not_available", got)
	}
}

func TestOnlyPrimaryOfferingsFeedServiceAvailability(t *testing.T) {
	in := fixture()
	in.Overrides = Overrides{Related: map[string]string{"Arthur Analytics": "Gerald"}}
	out := Merge(in)

	gerald := service(t, out, "Gerald")
	if len(gerald.Offerings) != 1 || gerald.Offerings[0] != "Arthur Analytics" {
		t.Fatalf("related offering not linked: %v", gerald.Offerings)
	}
	// Gerald's own availability comes from its endpoint, not from the related product.
	st := out.Sets[gerald.Set]
	if !reflect.DeepEqual(st.Available, []string{"eu-west-2"}) {
		t.Fatalf("gerald available = %v", st.Available)
	}
}

func TestOperationsAreUnionedAndKeepKnownAvailability(t *testing.T) {
	out := Merge(fixture())

	ops := map[string]aws.CatalogOperation{}
	for _, o := range out.Operations["Rupert Queue"] {
		ops[o.Name] = o
	}
	if len(ops) != 3 {
		t.Fatalf("operations = %v", ops)
	}
	if out.Sets[ops["SendGerald"].Set].Status("eu-west-2") != aws.Available {
		t.Fatal("SendGerald should be available in eu-west-2")
	}
	if out.Sets[ops["NewArthur"].Set].Status("eu-west-2") != aws.Planning {
		t.Fatal("an operation only the Builder Center knows keeps its planning status")
	}
	if ops["ListArthur"].Set != "" {
		t.Fatal("an SDK-only operation has no region data and must stay unknown")
	}
}

func TestUnresolvedNamesAreReportedNotGuessed(t *testing.T) {
	out := Merge(fixture())

	if !reflect.DeepEqual(out.Unmapped.SDKServices, []string{"Removed Service"}) {
		t.Fatalf("sdk = %v", out.Unmapped.SDKServices)
	}
	if !reflect.DeepEqual(out.Unmapped.Offerings, []string{"Arthur Analytics"}) {
		t.Fatalf("offerings = %v", out.Unmapped.Offerings)
	}
	if !reflect.DeepEqual(out.Unmapped.CloudFormation, []string{"AWS::Nobody"}) {
		t.Fatalf("cfn = %v", out.Unmapped.CloudFormation)
	}
	if !reflect.DeepEqual(out.Unmapped.Endpoints, []string{"unknown-key"}) {
		t.Fatalf("endpoints = %v", out.Unmapped.Endpoints)
	}
}

func TestEndpointOverrideResolvesAKeyNoPrefixMatches(t *testing.T) {
	in := fixture()
	in.Overrides = Overrides{Endpoints: map[string]string{"unknown-key": "Gerald"}}
	out := Merge(in)

	if got := out.Sets[service(t, out, "Gerald").Set].Status("us-east-1"); got != aws.Available {
		t.Fatalf("Gerald in us-east-1 = %s, want available through the override", got)
	}
	if len(out.Unmapped.Endpoints) != 0 {
		t.Fatalf("endpoints still unmapped: %v", out.Unmapped.Endpoints)
	}
}

func TestEveryOverrideTargetsARealService(t *testing.T) {
	o, err := DefaultOverrides()
	if err != nil {
		t.Fatal(err)
	}
	known, err := data.ServiceManifest()
	if err != nil {
		t.Fatal(err)
	}
	for section, m := range map[string]map[string]string{
		"services": o.Services, "related": o.Related, "sdkServices": o.SDKServices,
		"endpoints": o.Endpoints, "cloudFormation": o.CloudFormation,
	} {
		for name, id := range m {
			if _, ok := known[id]; !ok {
				t.Errorf("%s override %q points at %q, which is not a botocore service", section, name, id)
			}
		}
	}
}

func TestRegionsKeepEveryPartitionAndFlagGlobalAndEarlyRegions(t *testing.T) {
	out := Merge(fixture())

	byID := map[string]aws.CatalogRegion{}
	for _, r := range out.Regions {
		byID[r.ID] = r
	}
	if byID["cn-north-1"].Partition != "aws-cn" || byID["cn-north-1"].Capabilities != nil {
		t.Fatalf("cn-north-1 = %+v: kept, but without Builder Center data", byID["cn-north-1"])
	}
	if !byID["aws-global"].Global || byID["eu-west-2"].Global {
		t.Fatal("only pseudo regions are flagged global")
	}
	if c := byID["eu-west-2"].Capabilities; c == nil || !c.Operations {
		t.Fatalf("capabilities not attached: %+v", byID["eu-west-2"])
	}
	if _, ok := byID["eu-future-1"]; !ok || !reflect.DeepEqual(out.NewRegions, []string{"eu-future-1"}) {
		t.Fatalf("a region only the Builder Center knows must be kept and reported: %v", out.NewRegions)
	}
}

func TestCloudFormationTreeResolvesService(t *testing.T) {
	out := Merge(fixture())

	var root aws.CatalogNode
	for _, n := range out.CFN {
		if n.Name == "AWS::RupertQueue" {
			root = n
		}
	}
	if root.Service != "Rupert Queue" || len(root.Children) != 1 || root.Children[0].Name != "AWS::RupertQueue::Queue" {
		t.Fatalf("root = %+v", root)
	}
}

func TestMergeIsDeterministic(t *testing.T) {
	first := Merge(fixture())
	for range 5 {
		if next := Merge(fixture()); !reflect.DeepEqual(first, next) {
			t.Fatal("two merges of the same input differ")
		}
	}
}

func TestNormalise(t *testing.T) {
	for in, want := range map[string]string{
		"Amazon API Gateway": "apigateway",
		"API Gateway":        "apigateway",
		"AWS IoT Core":       "iotcore",
		" Route 53 ":         "route53",
	} {
		if got := normalise(in); got != want {
			t.Errorf("normalise(%q) = %q, want %q", in, got, want)
		}
	}
	if got := parenthetical("Amazon Elastic Compute Cloud (EC2)"); got != "EC2" {
		t.Errorf("parenthetical = %q", got)
	}
}
