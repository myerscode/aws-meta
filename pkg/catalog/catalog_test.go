package catalog

import (
	"errors"
	"testing"

	"github.com/myerscode/aws-meta/internal/aws"
)

func TestEveryPartitionIsExposedIncludingSovereignAndIsolated(t *testing.T) {
	regions, err := Regions()
	if err != nil {
		t.Fatal(err)
	}
	partitions := map[string]bool{}
	for _, r := range regions {
		partitions[r.Partition] = true
	}
	for _, want := range []string{"aws", "aws-cn", "aws-us-gov", "aws-eusc", "aws-iso"} {
		if !partitions[want] {
			t.Errorf("partition %s is missing", want)
		}
	}
}

func TestPseudoRegionsAreFlaggedGlobal(t *testing.T) {
	global, err := Region("aws-global")
	if err != nil {
		t.Fatal(err)
	}
	london, err := Region("eu-west-2")
	if err != nil {
		t.Fatal(err)
	}
	if !global.Global || london.Global {
		t.Fatalf("global flags: aws-global=%v eu-west-2=%v", global.Global, london.Global)
	}
}

func TestRegionsAndServicesHaveNoDuplicates(t *testing.T) {
	regions, _ := Regions()
	seen := map[string]bool{}
	for _, r := range regions {
		if seen[r.ID] {
			t.Errorf("region %s appears twice", r.ID)
		}
		seen[r.ID] = true
	}
	services, _ := Services()
	seen = map[string]bool{}
	for _, s := range services {
		if seen[s.ID] {
			t.Errorf("service %s appears twice", s.ID)
		}
		seen[s.ID] = true
	}
}

func TestServiceCombinesSDKMetadataWithAvailability(t *testing.T) {
	s3, err := Service("S3")
	if err != nil {
		t.Fatal(err)
	}
	if s3.EndpointPrefix == "" || s3.Name == "" {
		t.Fatalf("SDK metadata missing: %+v", s3)
	}
	st, err := ServiceAvailability("S3")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status("us-east-1") != aws.Available {
		t.Fatalf("S3 in us-east-1 = %s", st.Status("us-east-1"))
	}
}

func TestServicesInRegionAgreesWithServiceAvailability(t *testing.T) {
	in, err := ServicesInRegion("us-east-1")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, id := range in.Available {
		if id == "S3" {
			found = true
		}
	}
	if !found {
		t.Fatal("S3 should be listed as available in us-east-1")
	}
}

func TestOperationsCarryAvailabilityWhereKnown(t *testing.T) {
	ops, err := Operations("S3")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range ops {
		if o.Name == "PutObject" {
			if o.Availability.Status("us-east-1") != aws.Available {
				t.Fatalf("PutObject in us-east-1 = %s", o.Availability.Status("us-east-1"))
			}
			return
		}
	}
	t.Fatal("PutObject missing")
}

func TestEverySetReferenceResolves(t *testing.T) {
	services, _ := Services()
	for _, s := range services {
		if _, err := Status(s.Set); err != nil {
			t.Errorf("service %s: %v", s.ID, err)
		}
		ops, err := Operations(s.ID)
		if err != nil {
			t.Errorf("operations of %s: %v", s.ID, err)
		}
		_ = ops
	}
	offerings, _ := Offerings()
	for _, o := range offerings {
		if _, err := Status(o.Set); err != nil {
			t.Errorf("offering %s: %v", o.Name, err)
		}
	}
}

func TestUnknownIsNotUnavailable(t *testing.T) {
	// The Builder Center does not cover the China partition, so a service
	// there has botocore endpoint data or nothing, and never "not available".
	st, err := ServiceAvailability("S3")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range st.NotAvailable {
		if r == "cn-north-1" || r == "us-iso-east-1" {
			t.Fatalf("%s reported not available without any source saying so", r)
		}
	}
}

func TestCloudFormationResourceLookup(t *testing.T) {
	bucket, err := CloudFormationResource("AWS::S3::Bucket")
	if err != nil {
		t.Fatal(err)
	}
	st, err := Status(bucket.Set)
	if err != nil || st.Status("us-east-1") != aws.Available {
		t.Fatalf("AWS::S3::Bucket in us-east-1: %v %v", st.Status("us-east-1"), err)
	}
}

func TestMissingIDsReturnNotFound(t *testing.T) {
	if _, err := Service("Rupert"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Service err = %v", err)
	}
	if _, err := Region("rupert-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Region err = %v", err)
	}
	if _, err := Operations("Rupert"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Operations err = %v", err)
	}
	if _, err := CloudFormationResource("AWS::Rupert::Gerald"); !errors.Is(err, ErrNotFound) {
		t.Errorf("CloudFormationResource err = %v", err)
	}
}

func TestMetaHasProvenance(t *testing.T) {
	v, err := DataVersion()
	if err != nil || v == "" {
		t.Fatalf("DataVersion = %q, %v", v, err)
	}
	at, err := GeneratedAt()
	if err != nil || at.IsZero() {
		t.Fatalf("GeneratedAt = %v, %v", at, err)
	}
}
