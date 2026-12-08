package aws

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestStatusPrefersAvailableOverStaleLists(t *testing.T) {
	s := RegionStatus{Available: []string{"eu-west-2"}, Planned: []string{"eu-west-3"}, NotAvailable: []string{"us-east-1"}}

	for region, want := range map[string]Availability{
		"eu-west-2": Available, "eu-west-3": Planned, "us-east-1": NotAvailable, "rupert-1": Unknown,
	} {
		if got := s.Status(region); got != want {
			t.Errorf("Status(%s) = %s, want %s", region, got, want)
		}
	}
}

func TestOperationRoundTripsAsACompactPair(t *testing.T) {
	in := CatalogOperations{"Rupert": {{Name: "SendGerald", Set: "ab12cd34"}, {Name: "ListArthur"}}}

	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"Rupert":[["SendGerald","ab12cd34"],["ListArthur",""]]}` {
		t.Fatalf("encoded = %s", b)
	}
	var out CatalogOperations
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip = %+v", out)
	}
}
