# Catalog Package

**Import:** `github.com/myerscode/aws-meta/pkg/catalog`

The catalog is the merged view of AWS regions, services, operations and CloudFormation resources. botocore (the SDK) and the [AWS Builder Center capabilities](https://builder.aws.com/build/capabilities/explore) are combined when the data is generated, so each thing appears **once**, with its SDK metadata and its regional availability together.

The `partitions`, `regions` and `services` packages still return the raw botocore data. Use `catalog` when you want one source with everything joined.

## Availability

Every entry carries availability as four lists of region ids:

| List | Meaning |
|---|---|
| `Available` | Generally available |
| `Planned` | Announced for the region |
| `Planning` | On the roadmap, not yet announced |
| `NotAvailable` | Not offered there |

A region in none of the lists is **unknown**. The Builder Center covers `aws`, `aws-us-gov` and `aws-eusc` only, so for `aws-cn` and the isolated partitions availability comes from botocore endpoints or is unknown. It is never reported as not available just because no source covers it.

Where botocore has an endpoint but the Builder Center says the service is not available, the Builder Center value is kept and the region is listed in the service's `Conflicts`.

## Functions

| Function | Returns |
|---|---|
| `Regions()` / `Region(id)` | Regions of every partition, with name, partition, a `Global` flag for pseudo regions such as `aws-global`, and Builder Center flags when covered |
| `Services()` / `Service(id)` | Services keyed by botocore ServiceId (`S3`), with SDK metadata, offerings and conflicts |
| `ServiceAvailability(id)` | Region statuses for a service |
| `ServicesInRegion(regionID)` | Service ids grouped as available, planned, planning and not available |
| `Operations(serviceID)` | Operations with their per-region availability where known |
| `Offerings()` | Builder Center products, with their features as children and a link to the service |
| `CloudFormation()` / `CloudFormationResource(id)` | CloudFormation services, resource types, configs and properties with availability |
| `Status(set)` | Resolves the `Set` key on any entry to its region statuses |
| `DataVersion()` / `GeneratedAt()` | The botocore release the data came from, and when it last changed |

Lookups return `ErrNotFound` (check with `errors.Is`) for an unknown id.

```go
import "github.com/myerscode/aws-meta/pkg/catalog"

where, err := catalog.ServiceAvailability("S3")
if err != nil {
    log.Fatal(err)
}
fmt.Println(where.Status("eu-west-2")) // available
fmt.Println(where.Planned)             // regions it is coming to

inRegion, _ := catalog.ServicesInRegion("eu-west-2")
fmt.Println(len(inRegion.Available), inRegion.Planned)
```

## How the data is merged

- A service is keyed by its botocore `ServiceId`. Builder Center names are resolved to it by normalised name, then by a reviewed override file (`cli/internal/catalog/overrides.json`). A name that cannot be resolved is listed in `catalog.meta.json` under `unmapped` and never guessed.
- Products that are part of a service ("Amazon RDS for MySQL") are linked to it as offerings but do not change its availability. Only the service's own entry does.
- Entries the Builder Center lists more than once are merged into one, with the most useful status per region winning (available, then planned, planning, not available).
- Operations are the union of botocore's list and the Builder Center's. An operation botocore knows but the Builder Center does not has no region data (unknown).
- A region only the Builder Center knows about is kept and listed under `newRegions` in the meta file. It usually appears there before an SDK release.

## Data files

Written to `pkg/data/manifests/` by `go run . generate` and embedded in the module:

- `catalog.regions.json`, `catalog.services.json`, `catalog.offerings.json`, `catalog.operations.json`, `catalog.cloudformation.json`
- `catalog.sets.json`: the shared table of region statuses. Entries refer to it with a short content hash, so adding one status does not renumber the others.
- `catalog.meta.json`: botocore version, generation time, counts, a content hash and the unmapped names.

The raw crawls are not archived. The generated timestamp only changes when the data does, so an unchanged night produces no diff.

## Generation guards

`generate` refuses to write the catalog, and exits with an error, when:

- the Builder Center crawl fails or ends short of its reported total,
- any entity count falls by more than 5% against the committed catalog,
- a region disappears,
- more than 2% of the Builder Center SDK services cannot be mapped to botocore.

The committed catalog is left untouched. Use `generate --skip-capabilities` to update the botocore data only.

The Builder Center API is public but undocumented, so its shape can change without notice.
