package generate

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myerscode/aws-meta/cli/internal/capabilities"
	"github.com/myerscode/aws-meta/internal/aws"
	"github.com/myerscode/aws-meta/pkg/data"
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
		case capabilities.EndpointServices:
			_, _ = fmt.Fprint(w, `{"items":[{"id":"1","name":"Rupert","type":"SERVICE","available":[{"name":"eu-west-2"}]}],"totalCount":1}`)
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

func catalogFor(dir string, srv *httptest.Server, now time.Time) Dataset {
	return Dataset{
		OutputDir: dir,
		Client:    &capabilities.Client{BaseURL: srv.URL, HTTP: http.DefaultClient, Backoff: time.Millisecond},
		Now:       func() time.Time { return now },
	}
}

func manifest(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(data.Dir), name))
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
	if !strings.Contains(manifest(t, dir, data.ServicesFile), `"id": "Rupert"`) {
		t.Fatal("service missing from the catalog")
	}
	if !strings.Contains(manifest(t, dir, data.MetaFile), `"botocoreVersion": "1.0.0"`) {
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
	before := manifest(t, dir, data.MetaFile)
	if err := catalogFor(dir, srv, first.Add(48*time.Hour)).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	if after := manifest(t, dir, data.MetaFile); after != before {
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
	if _, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(data.Dir), data.MetaFile)); !os.IsNotExist(statErr) {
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
	before := manifest(t, dir, data.ServicesFile)

	p, s, e = inputs() // Gerald vanished upstream
	err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.1", p, s, e)
	if err == nil || !strings.Contains(err.Error(), "services fell") {
		t.Fatalf("err = %v, want the services guard", err)
	}
	if manifest(t, dir, data.ServicesFile) != before {
		t.Fatal("a tripped guard must leave the committed catalog untouched")
	}
}

func TestSuccessfulRunLeavesNoStagingFiles(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(data.Dir)))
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

func TestSkipCapabilitiesUpsertsBotocoreAndKeepsBuilderCenterData(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	crawled := read(t, dir)

	// botocore ships a new service and a new Rupert operation; the crawl is skipped.
	s["Gerald"] = aws.ServiceSchema{ServiceId: "Gerald", ServiceFullName: "Gerald", EndpointPrefix: "gerald"}
	rupert := s["Rupert"]
	rupert.Operations = []string{"SendArthur"}
	s["Rupert"] = rupert
	skip := catalogFor(dir, fakeAPI(t, http.StatusForbidden), time.Now())
	skip.SkipCapabilities = true
	if err := skip.Generate(context.Background(), "1.0.1", p, s, e); err != nil {
		t.Fatalf("a skipped crawl must not touch the network: %v", err)
	}
	got := read(t, dir)

	byID := map[string]aws.Service{}
	for _, svc := range got.Services {
		byID[svc.ID] = svc
	}
	if _, ok := byID["Gerald"]; !ok {
		t.Fatal("the new botocore service was not inserted")
	}
	if _, ok := byID["Rupert"].Operations["SendArthur"]; !ok {
		t.Fatal("the new botocore operation was not inserted")
	}
	was := map[string]aws.Service{}
	for _, svc := range crawled.Services {
		was[svc.ID] = svc
	}
	if byID["Rupert"].Availability != was["Rupert"].Availability || len(byID["Rupert"].Offerings) == 0 {
		t.Fatalf("Builder Center data on Rupert was lost: %+v", byID["Rupert"])
	}
	if got.Regions[0].Capabilities == nil {
		t.Fatal("region capabilities were lost")
	}
	if !reflect.DeepEqual(got.Offerings, crawled.Offerings) {
		t.Fatal("offerings must be carried over untouched")
	}
	if got.Meta.BotocoreVersion != "1.0.1" {
		t.Fatalf("botocore version = %s", got.Meta.BotocoreVersion)
	}
}

func TestRegeneratingTheSameDataChangesNoFile(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	srv := fakeAPI(t, http.StatusOK, "Rupert")
	if err := catalogFor(dir, srv, time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, name := range []string{data.PartitionsFile, data.RegionsFile, data.ServicesFile, data.AvailabilityFile, data.OfferingsFile, data.CloudFormationFile, data.MetaFile} {
		before[name] = manifest(t, dir, name)
	}

	if err := catalogFor(dir, srv, time.Now().Add(72*time.Hour)).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	for name, was := range before {
		if manifest(t, dir, name) != was {
			t.Errorf("%s changed although the data did not", name)
		}
	}
}

func TestManifestsArePrettyPrinted(t *testing.T) {
	dir := t.TempDir()
	p, s, e := inputs()
	if err := catalogFor(dir, fakeAPI(t, http.StatusOK, "Rupert"), time.Now()).Generate(context.Background(), "1.0.0", p, s, e); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(manifest(t, dir, data.ServicesFile), "\n  \"id\": \"Rupert\"") {
		t.Fatal("services.json is not indented like the botocore archives")
	}
}

func read(t *testing.T, dir string) aws.Dataset {
	t.Helper()
	d, err := data.Reader{FS: os.DirFS(filepath.Join(dir, "pkg", "data"))}.Dataset()
	if err != nil {
		t.Fatal(err)
	}
	return d
}
