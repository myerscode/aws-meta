// Package data reads the embedded dataset: partitions, regions, services,
// availability, offerings and CloudFormation resources, merged from botocore
// and the AWS Builder Center capabilities. Each file holds one kind of record,
// once. The partitions, regions and services packages derive their results
// from it.
package data

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"sync"

	"github.com/myerscode/aws-meta/internal/aws"
)

//go:embed manifests/*
var manifestsFS embed.FS

var manifestDirectoryName = "manifests"

// Dir is where the generator writes the manifests, relative to the repository root.
const Dir = "pkg/data/manifests"

// Manifest file names.
const (
	PartitionsFile     = "partitions.json"
	RegionsFile        = "regions.json"
	ServicesFile       = "services.json"
	AvailabilityFile   = "availability.json"
	OfferingsFile      = "offerings.json"
	CloudFormationFile = "cloudformation.json"
	MetaFile           = "meta.json"
)

// Reader reads manifests from FS, whose root holds a manifests directory.
type Reader struct{ FS fs.FS }

// Embedded reads the manifests compiled into the module.
func Embedded() Reader { return Reader{FS: manifestsFS} }

func read[T any](r Reader, name string) (v T, err error) {
	b, err := fs.ReadFile(r.FS, path.Join(manifestDirectoryName, name))
	if err != nil {
		return v, fmt.Errorf("error reading manifest file %s: %w", name, err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return v, fmt.Errorf("error parsing manifest file %s: %w", name, err)
	}
	return v, nil
}

func (r Reader) Partitions() ([]aws.Partition, error) {
	return read[[]aws.Partition](r, PartitionsFile)
}
func (r Reader) Regions() ([]aws.Region, error)   { return read[[]aws.Region](r, RegionsFile) }
func (r Reader) Services() ([]aws.Service, error) { return read[[]aws.Service](r, ServicesFile) }
func (r Reader) Availability() (map[string]aws.RegionStatus, error) {
	return read[map[string]aws.RegionStatus](r, AvailabilityFile)
}
func (r Reader) Offerings() ([]aws.Node, error)      { return read[[]aws.Node](r, OfferingsFile) }
func (r Reader) CloudFormation() ([]aws.Node, error) { return read[[]aws.Node](r, CloudFormationFile) }
func (r Reader) Meta() (aws.Meta, error)             { return read[aws.Meta](r, MetaFile) }

// Dataset reads every manifest. A manifest that does not exist yet is left
// empty, so the generator can run against an empty directory.
func (r Reader) Dataset() (aws.Dataset, error) {
	var d aws.Dataset
	var errs []error
	load := func(err error) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	var err error
	d.Partitions, err = r.Partitions()
	load(err)
	d.Regions, err = r.Regions()
	load(err)
	d.Services, err = r.Services()
	load(err)
	d.Availability, err = r.Availability()
	load(err)
	d.Offerings, err = r.Offerings()
	load(err)
	d.CloudFormation, err = r.CloudFormation()
	load(err)
	d.Meta, err = r.Meta()
	load(err)
	return d, errors.Join(errs...)
}

// source caches the three files the botocore-shaped functions derive from.
type source struct {
	once       sync.Once
	partitions []aws.Partition
	regions    []aws.Region
	services   []aws.Service
	err        error
}

var embedded source

func (s *source) load() error {
	s.once.Do(func() {
		r := Embedded()
		if s.partitions, s.err = r.Partitions(); s.err != nil {
			return
		}
		if s.regions, s.err = r.Regions(); s.err != nil {
			return
		}
		s.services, s.err = r.Services()
	})
	return s.err
}

// PartitionManifest returns the partitions with their regions, in the shape
// botocore publishes them. Regions only the Builder Center knows are left out.
func PartitionManifest() (aws.PartitionSchemas, error) {
	if err := embedded.load(); err != nil {
		return nil, err
	}
	return partitionSchemas(embedded.partitions, embedded.regions), nil
}

func partitionSchemas(partitions []aws.Partition, regions []aws.Region) aws.PartitionSchemas {
	var out aws.PartitionSchemas
	for _, p := range partitions {
		schema := aws.PartitionSchema{
			ID:                   p.ID,
			RegionRegex:          p.RegionRegex,
			DNSSuffix:            p.DNSSuffix,
			DualStackDNSSuffix:   p.DualStackDNSSuffix,
			ImplicitGlobalRegion: p.ImplicitGlobalRegion,
		}
		for _, r := range regions {
			if r.Partition == p.ID && !r.Unreleased {
				schema.Regions = append(schema.Regions, aws.PartitionRegion{RegionId: r.ID, RegionName: r.Name})
			}
		}
		sort.Slice(schema.Regions, func(i, j int) bool { return schema.Regions[i].RegionId < schema.Regions[j].RegionId })
		out = append(out, schema)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// RegionsManifest returns, per partition, the regions that have botocore
// endpoints and the service keys with an endpoint in each.
func RegionsManifest() (aws.RegionSchemas, error) {
	if err := embedded.load(); err != nil {
		return nil, err
	}
	return regionSchemas(embedded.partitions, embedded.regions), nil
}

func regionSchemas(partitions []aws.Partition, regions []aws.Region) aws.RegionSchemas {
	var out aws.RegionSchemas
	for _, p := range partitions {
		schema := aws.RegionSchema{PartitionID: p.ID, Regions: []aws.RegionSummary{}}
		for _, r := range regions {
			if r.Partition == p.ID && !r.Unreleased && len(r.Endpoints) > 0 {
				schema.Regions = append(schema.Regions, aws.RegionSummary{RegionName: r.ID, Services: r.Endpoints})
			}
		}
		sort.Slice(schema.Regions, func(i, j int) bool { return schema.Regions[i].RegionName < schema.Regions[j].RegionName })
		out = append(out, schema)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PartitionID < out[j].PartitionID })
	return out
}

// ServiceManifest returns the services in the shape botocore publishes them.
func ServiceManifest() (aws.ServiceSchemas, error) {
	if err := embedded.load(); err != nil {
		return nil, err
	}
	return serviceSchemas(embedded.services), nil
}

func serviceSchemas(services []aws.Service) aws.ServiceSchemas {
	out := make(aws.ServiceSchemas, len(services))
	for _, s := range services {
		var ops []string
		for name := range s.Operations {
			ops = append(ops, name)
		}
		sort.Strings(ops)
		out[s.ID] = aws.ServiceSchema{
			APIVersion:       s.APIVersion,
			ServiceId:        s.ID,
			ServiceFullName:  s.Name,
			EndpointPrefix:   s.EndpointPrefix,
			GlobalEndpoint:   s.GlobalEndpoint,
			SignatureVersion: s.SignatureVersion,
			Protocol:         s.Protocol,
			JSONVersion:      s.JSONVersion,
			TargetPrefix:     s.TargetPrefix,
			Operations:       ops,
		}
	}
	return out
}
