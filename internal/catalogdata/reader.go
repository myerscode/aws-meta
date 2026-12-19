// Package catalogdata holds the generated catalog manifests. They live apart
// from pkg/data so programs that only use partitions, regions or services do
// not embed the (larger) catalog.
package catalogdata

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"

	"github.com/myerscode/aws-meta/internal/aws"
)

//go:embed manifests/*
var embedded embed.FS

// Dir is where the generator writes the manifests, relative to the repository root.
const Dir = "internal/catalogdata/manifests"

// Manifest file names.
const (
	Regions    = "catalog.regions.json"
	Services   = "catalog.services.json"
	Offerings  = "catalog.offerings.json"
	Operations = "catalog.operations.json"
	CFN        = "catalog.cloudformation.json"
	Sets       = "catalog.sets.json"
	Meta       = "catalog.meta.json"
)

// Reader reads catalog manifests from FS, whose root holds a manifests directory.
type Reader struct{ FS fs.FS }

// Embedded reads the manifests compiled into the module.
func Embedded() Reader { return Reader{FS: embedded} }

func read[T any](r Reader, name string) (v T, err error) {
	b, err := fs.ReadFile(r.FS, path.Join("manifests", name))
	if err != nil {
		return v, fmt.Errorf("reading catalog manifest %s: %w", name, err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return v, fmt.Errorf("parsing catalog manifest %s: %w", name, err)
	}
	return v, nil
}

func (r Reader) Regions() ([]aws.CatalogRegion, error) { return read[[]aws.CatalogRegion](r, Regions) }
func (r Reader) Services() ([]aws.CatalogService, error) {
	return read[[]aws.CatalogService](r, Services)
}
func (r Reader) Offerings() ([]aws.CatalogNode, error) { return read[[]aws.CatalogNode](r, Offerings) }
func (r Reader) Operations() (aws.CatalogOperations, error) {
	return read[aws.CatalogOperations](r, Operations)
}
func (r Reader) CloudFormation() ([]aws.CatalogNode, error) { return read[[]aws.CatalogNode](r, CFN) }
func (r Reader) Sets() (map[string]aws.RegionStatus, error) {
	return read[map[string]aws.RegionStatus](r, Sets)
}
func (r Reader) Meta() (aws.CatalogMeta, error) { return read[aws.CatalogMeta](r, Meta) }
