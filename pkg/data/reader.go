package data

import (
	"embed"
	"encoding/json"
	"fmt"
	"path"

	"github.com/myerscode/aws-meta/internal/aws"
)

//go:embed manifests/*
var manifestsFS embed.FS

var manifestDirectoryName = "manifests"

func getManifestFile(file string) ([]byte, error) {
	filePath := path.Join(manifestDirectoryName, file)
	content, err := manifestsFS.ReadFile(filePath)

	if err != nil {
		return nil, fmt.Errorf("error reading manifest file %s: %w", filePath, err)
	}

	return content, nil
}

func PartitionManifest() (aws.PartitionSchemas, error) {
	jsonData, err := getManifestFile(`botocore.partitions.json`)

	if err != nil {
		return nil, err
	}

	var testData aws.PartitionSchemas

	if err := json.Unmarshal(jsonData, &testData); err != nil {
		return nil, err
	}

	return testData, nil
}

func RegionsManifest() (aws.RegionSchemas, error) {
	jsonData, err := getManifestFile(`botocore.regions.json`)

	if err != nil {
		return nil, err
	}

	var testData aws.RegionSchemas

	if err := json.Unmarshal(jsonData, &testData); err != nil {
		return nil, err
	}

	return testData, nil
}

func ServiceManifest() (aws.ServiceSchemas, error) {
	jsonData, err := getManifestFile(`botocore.services.json`)

	if err != nil {
		return nil, err
	}

	var testData aws.ServiceSchemas

	if err := json.Unmarshal(jsonData, &testData); err != nil {
		return nil, err
	}

	return testData, nil
}

func readManifest(file string, out any) error {
	jsonData, err := getManifestFile(file)
	if err != nil {
		return err
	}
	return json.Unmarshal(jsonData, out)
}

// CatalogRegionsManifest reads the merged regions.
func CatalogRegionsManifest() (v []aws.CatalogRegion, err error) {
	return v, readManifest(`catalog.regions.json`, &v)
}

// CatalogServicesManifest reads the merged services.
func CatalogServicesManifest() (v []aws.CatalogService, err error) {
	return v, readManifest(`catalog.services.json`, &v)
}

// CatalogOfferingsManifest reads the Builder Center offerings.
func CatalogOfferingsManifest() (v []aws.CatalogNode, err error) {
	return v, readManifest(`catalog.offerings.json`, &v)
}

// CatalogOperationsManifest reads the merged operations.
func CatalogOperationsManifest() (v aws.CatalogOperations, err error) {
	return v, readManifest(`catalog.operations.json`, &v)
}

// CatalogCloudFormationManifest reads the CloudFormation availability trees.
func CatalogCloudFormationManifest() (v []aws.CatalogNode, err error) {
	return v, readManifest(`catalog.cloudformation.json`, &v)
}

// CatalogSetsManifest reads the shared region status table.
func CatalogSetsManifest() (v map[string]aws.RegionStatus, err error) {
	return v, readManifest(`catalog.sets.json`, &v)
}

// CatalogMetaManifest reads the catalog provenance.
func CatalogMetaManifest() (v aws.CatalogMeta, err error) {
	return v, readManifest(`catalog.meta.json`, &v)
}
