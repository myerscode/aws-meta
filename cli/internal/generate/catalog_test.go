package generate

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/internal/aws"
	"github.com/myerscode/aws-meta/internal/catalogdata"
)

// fakeAPI serves a tiny capabilities API. services controls how many Builder
// Center SDK services it reports.
func fakeAPI(t *testing.T, status int, sdkServices ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "regions":
			_, _ = fmt.Fprint(w, `{"items":[{"regionName":"eu-west-2","longName":"Europe (London)","partition":"aws","availabilityStatus":"GA"}]}`)
		case capabilities.EndpointAPI:
			items := []string{}
			for _, s := range sdkServices {
				items = append(items, fmt.Sprintf(`{"id":%q,"name":%q,"type":"SdkService"}`, s, s))
			}
			_, _ = fmt.Fprintf(w, `{"items":[%s],"totalCount":%d}`, strings.Join(items, ","), len(items))
		default:
			_, _ = fmt.Fprint(w, `{"items":[],"totalCount":0}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func inputs() (aws.PartitionSchemas, aws.ServiceSchemas, aws.RegionSchemas) {
	return aws.PartitionSchemas{{ID: "aws", Regions: []aws.PartitionRegion{{RegionId: "eu-west-2", RegionName: "Europe (London)"}}}},
		aws.ServiceSchemas{"Rupert": {ServiceId: "Rupert", ServiceFullName: "Rupert", EndpointPrefix: "rupert"}},
		aws.RegionSchemas{{PartitionID: "aws", Regions: []aws.RegionSummary{{RegionName: "eu-west-2", Services: []string{"rupert"}}}}}
}

func catalogFor(dir string, srv *httptest.Server, now time.Time) Catalog {
	return Catalog{
		OutputDir: dir,
		Client:    &capabilities.Client{BaseURL: srv.URL, HTTP: http.DefaultClient, Backoff: time.Millisecond},
		Now:       func() time.Time { return now },
	}
}

func manifest(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(catalogdata.Dir), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestGenerateWritesTheCatalogManifests(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()

	err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(manifest(t, dir, catalogdata.Services), `"id":"Rupert"`) {
		t.Fatal("service missing from the catalog")
	}
	if !strings.Contains(manifest(t, dir, catalogdata.Meta), `"botocoreVersion": "1.0.0"`) {
		t.Fatal("meta missing the botocore version")
	}
}

func TestUnchangedDataKeepsTheOldTimestamp(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	srv := fakeAPI(t, http.StatusOK, "Rupert")
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	if err := catalogFor(dir, srv, first).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	before := manifest(t, dir, catalogdata.Meta)
	if err := catalogFor(dir, srv, first.Add(48*time.Hour)).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	if after := manifest(t, dir, catalogdata.Meta); after != before {
		t.Fatalf("a quiet night changed the meta:\n%s\n%s", before, after)
	}
}

func TestFailedCrawlWritesNothing(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()

	err := catalogFor(dir, fakeAPI(t, http.StatusForbidden), time.Now()).Generate(context.Background(), "1.0.0", p, s, e)
	if err == nil {
		t.Fatal("expected an error")
	}
	if _, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(catalogdata.Dir), catalogdata.Meta)); !os.IsNotExist(statErr) {
		t.Fatal("a failed crawl must not write a catalog")
	}
}

func TestGuardRejectsADropInServicesAndKeepsTheCommittedCatalog(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	s["Gerald"] = aws.ServiceSchema{ServiceId: "Gerald", ServiceFullName: "Gerald", EndpointPrefix: "gerald"}
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert", "Gerald"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	before := manifest(t, dir, catalogdata.Services)

	p, s, e = inputs() // Gerald vanished upstream
	err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.1", p, s, e)
	if err == nil || !strings.Contains(err.Error(), "services fell") {
		t.Fatalf("err = %v, want the services guard", err)
	}
	if manifest(t, dir, catalogdata.Services) != before {
		t.Fatal("a tripped guard must leave the committed catalog untouched")
	}
}

func TestAllowDropAcceptsAKnownRemoval(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	s["Gerald"] = aws.ServiceSchema{ServiceId: "Gerald", ServiceFullName: "Gerald", EndpointPrefix: "gerald"}
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert", "Gerald"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}

	p, s, e = inputs() // Gerald was removed upstream on purpose
	c := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now())
	c.AllowDrop = true
	if err := c.Generate(context.Background(), "1.0.1", p, s, e); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(manifest(t, dir, catalogdata.Services), `"id":"Gerald"`) {
		t.Fatal("the removed service should be gone from the catalog")
	}
}

func TestAllowDropStillRejectsUnmappedServices(t *testing.T) {
	p, s, e := inputs()
	c := catalogFor(t.TempDir(), fakeAPI(t, http.StatusOK, "Rupert", "Arthur"), time.Now())
	c.AllowDrop = true

	if err := c.Generate(context.Background(), "1.0.0", p, s, e); err == nil {
		t.Fatal("unmapped services must still fail the run")
	}
}

func TestSuccessfulRunLeavesNoStagingFiles(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(catalogdata.Dir)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range entries {
		if strings.HasSuffix(f.Name(), ".tmp") {
			t.Fatalf("leftover staging file %s", f.Name())
		}
	}
}

func TestGuardRejectsAVanishedRegion(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	p[0].Regions = append(p[0].Regions, aws.PartitionRegion{RegionId: "eu-west-3", RegionName: "Europe (Paris)"})
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}

	p, s, e = inputs()
	err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.1", p, s, e)
	if err == nil || !strings.Contains(err.Error(), "eu-west-3 disappeared") {
		t.Fatalf("err = %v, want the region guard", err)
	}
}

func TestGuardRejectsTooManyUnmappedSDKServices(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()

	// One of two Builder Center services has no botocore match: 50% unmapped.
	err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert", "Arthur"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e)
	if err == nil || !strings.Contains(err.Error(), "could not be mapped") {
		t.Fatalf("err = %v, want the unmapped guard", err)
	}
}
