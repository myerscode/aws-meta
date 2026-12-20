# Catalog Package

**Import:** `github.com/myerscode/aws-meta/pkg/catalog`

The catalog is the merged view of AWS regions, services, operations and CloudFormation resources. botocore (the SDK) and the [AWS Builder Center capabilities](https://builder.aws.com/build/capabilities/explore) are combined when the data is generated, so each thing appears **once**, with its SDK metadata and its regional availability together.

There is one dataset. The `partitions`, `regions` and `services` packages read the same files and return the botocore-shaped results they always have; `catalog` adds the Builder Center data (availability, roadmap, features, CloudFormation).

## Availability

Every entry carries availability as four lists of region ids:

| List | Meaning |
|---|---|
| `Available` | Generally available |
| `Planned` | Announced for the region |
| `Planning` | On the roadmap, not yet announced |
| `NotAvailable` | Not offered there |

A region in none of the lists is **unknown**. The Builder Center covers `aws`, `aws-us-gov` and `aws-eusc` only, so for `aws-cn` and the isolated partitions availability comes from botocore endpoints or is unknown. It is never reported as not available just because no source covers it.

## Sources and which one wins

The dataset is a new source of truth built from two sources that can each be ahead of, or behind, the other:

- **botocore** is the SDK's view. Its endpoint list is complete for the partitions it covers (including `aws-cn` and the isolated partitions), but it only changes when the SDK ships. It can list an endpoint in a region before the service launches there, or keep one after a service is withdrawn.
- **The AWS Builder Center** states availability and roadmap directly and moves with AWS announcements, so it is usually more current. It covers only `aws`, `aws-us-gov` and `aws-eusc`.

The two are combined per region, never kept side by side:

1. Where the Builder Center has a status for a region (available, not available, planned or planning), that status is used, even if botocore has an endpoint there.
2. Where it has nothing, a botocore endpoint makes the service available.
3. Where neither has data, the region is unknown.

The rule prefers the Builder Center where it speaks because it states availability directly. When botocore is the one that is ahead, such as an endpoint in a region the Builder Center has not listed yet, rule 2 applies and botocore fills the gap. Once the Builder Center lists that region, its status replaces botocore's on the next generation.

Disagreements are not flagged in the data: the result is the single combined answer. The raw botocore endpoint keys stay in `regions.json`, because the `partitions`, `regions` and `services` packages return them, so those packages still reflect botocore alone.

## Functions

| Function | Returns |
|---|---|
| `Regions()` / `Region(id)` | Regions of every partition, with name, partition, a `Global` flag for pseudo regions such as `aws-global`, and Builder Center flags when covered |
| `Services()` / `Service(id)` | `ServiceInfo` keyed by botocore ServiceId (`S3`): SDK metadata, linked offerings (derived from `offerings.json`) and `Availability` |
| `ServiceAvailability(id)` | Region statuses for a service |
| `ServicesInRegion(regionID)` | Service ids grouped as available, planned, planning and not available |
| `Operations(serviceID)` | Operations with their per-region availability where known |
| `Offerings()` | `Node` trees of Builder Center products, with features as children, a `Service` link and `Availability` |
| `CloudFormation()` / `CloudFormationResource(id)` | `Node` trees of CloudFormation services, resource types, configs and properties, each with `Availability` |
| `DataVersion()` / `GeneratedAt()` | The botocore release the data came from, and when it last changed |

Returned values share an in-memory cache, so treat them as read-only. Lookups return `ErrNotFound` (check with `errors.Is`) for an unknown id.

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

- A service is keyed by its botocore `ServiceId`. Builder Center names are resolved to it by normalised name, then by a reviewed override file (`cli/internal/catalog/overrides.json`). A name that cannot be resolved is listed in `meta.json` under `unmapped` and never guessed.
- Products that are part of a service ("Amazon RDS for MySQL", "AWS Verified Access" under EC2) are linked to it as offerings (`related` in the overrides) but do not change its availability. Only the service's own entry (`services` in the overrides) does.
- botocore endpoint keys that match no service prefix (`data.iot`) are resolved by the `endpoints` overrides.
- Entries the Builder Center lists more than once are merged into one, with the most useful status per region winning (available, then planned, planning, not available).
- A service's operations are botocore's list, each with the Builder Center's availability where it knows the operation (otherwise unknown). Operations only the Builder Center lists are kept apart as unreleased (`Unreleased` on the result), so the SDK list stays what botocore publishes.
- A region only the Builder Center knows about is kept, marked `unreleased`, and listed under `newRegions` in the meta file. It usually appears there before an SDK release. `partitions` and `regions` leave it out until botocore has it.

## Data files

Written to `pkg/data/manifests/` by `go run . generate` and embedded in the module. Each file holds one kind of record, once, pretty-printed like the botocore archives:

- `partitions.json`: the partitions and their DNS settings.
- `regions.json`: every region with its partition, `global` and `unreleased` flags, the botocore endpoint keys for the region and the Builder Center flags.
- `services.json`: every service with its SDK metadata, availability and operations (each with its availability key). The offerings linked to a service are not stored here; they come from the `service` link in `offerings.json`.
- `availability.json`: the shared table of region statuses. Entries refer to it with a short content hash, so adding one status does not renumber the others.
- `offerings.json` and `cloudformation.json`: the Builder Center product trees and the CloudFormation availability trees.
- `meta.json`: botocore version, generation time, counts, a content hash and the unmapped names.

The raw crawls are not archived. The botocore snapshots in `pkg/data/archive` are unchanged.

### Upserts

`generate` upserts into these files by id: a record is updated in place, a new one is inserted, and the files are written in id order, so a night with no change writes identical files and a change shows only the records that changed. The generated timestamp only moves when the data does.

With `--skip-capabilities` botocore still upserts what it owns (partitions, regions, endpoints, SDK service fields and operations). Everything the Builder Center supplied (region flags, offerings, availability, CloudFormation) is carried over as it was.

## Generation guards

`generate` refuses to write the dataset, and exits with an error, when:

- the Builder Center crawl fails or ends short of its reported total,
- any entity count falls by more than 5% against the committed dataset,
- a region disappears,
- more than 2% of the Builder Center SDK services cannot be mapped to botocore.

The committed files are left untouched. Files are staged and renamed into place, so a failure part-way never leaves a mix of old and new.

- `generate --skip-capabilities` updates the botocore data only (see Upserts).

The Builder Center API is public but undocumented, so its shape can change without notice.
