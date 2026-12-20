package data

import (
	"reflect"
	"testing"

	"github.com/myerscode/aws-meta/internal/aws"
)

var partitions = []aws.Partition{{ID: "aws-cn"}, {ID: "aws"}}

var regions = []aws.Region{
	{ID: "eu-west-2", Name: "Europe (London)", Partition: "aws", Endpoints: []string{"gerald", "rupert"}},
	{ID: "aws-global", Name: "aws global region", Partition: "aws"},
	{ID: "eu-future-1", Name: "Europe (Future)", Partition: "aws", Unreleased: true, Endpoints: []string{"rupert"}},
	{ID: "cn-north-1", Name: "China (Beijing)", Partition: "aws-cn", Endpoints: []string{"rupert"}},
}

func TestPartitionSchemasListRegionsSortedAndSkipUnreleased(t *testing.T) {
	got := partitionSchemas(partitions, regions)

	if got[0].ID != "aws" || got[1].ID != "aws-cn" {
		t.Fatalf("partitions not sorted by id: %v, %v", got[0].ID, got[1].ID)
	}
	want := []aws.PartitionRegion{{RegionId: "aws-global", RegionName: "aws global region"}, {RegionId: "eu-west-2", RegionName: "Europe (London)"}}
	if !reflect.DeepEqual(got[0].Regions, want) {
		t.Fatalf("aws regions = %+v", got[0].Regions)
	}
}

func TestRegionSchemasOnlyHoldRegionsWithEndpoints(t *testing.T) {
	got := regionSchemas(partitions, regions)

	// aws-global has no endpoints, and the unreleased region is not in botocore.
	if len(got[0].Regions) != 1 || got[0].Regions[0].RegionName != "eu-west-2" {
		t.Fatalf("aws regions = %+v", got[0].Regions)
	}
	if !reflect.DeepEqual(got[0].Regions[0].Services, []string{"gerald", "rupert"}) {
		t.Fatalf("services = %v", got[0].Regions[0].Services)
	}
}

func TestServiceSchemasListOperationsSortedByName(t *testing.T) {
	got := serviceSchemas([]aws.Service{{
		ID: "Rupert", Name: "Amazon Rupert", EndpointPrefix: "rupert",
		Operations: map[string]string{"SendGerald": "aa", "ListArthur": ""},
	}})

	svc := got["Rupert"]
	if svc.ServiceFullName != "Amazon Rupert" || svc.EndpointPrefix != "rupert" {
		t.Fatalf("service = %+v", svc)
	}
	if !reflect.DeepEqual(svc.Operations, []string{"ListArthur", "SendGerald"}) {
		t.Fatalf("operations = %v", svc.Operations)
	}
}
