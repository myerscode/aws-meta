package aws

import "testing"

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

func TestSortedCopySortsAndDeduplicates(t *testing.T) {
	got := RegionStatus{Available: []string{"b", "a", "b"}}.SortedCopy()

	if len(got.Available) != 2 || got.Available[0] != "a" || got.Available[1] != "b" {
		t.Fatalf("SortedCopy = %v", got.Available)
	}
}
