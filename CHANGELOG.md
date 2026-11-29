# Changelog

All notable changes to this project will be documented in this file.

## v0.113.0 - 2026-11-29

### AWS Metadata v0.113.0

This release contains the latest AWS service, region, and partition data.

#### Go Library Usage

```bash
go get github.com/myerscode/aws-meta@v0.113.0

```
#### Quick Start

```go
import (
    "github.com/myerscode/aws-meta/pkg/partitions"
    "github.com/myerscode/aws-meta/pkg/services"
)

// Get all partitions
partitions := partitions.AllPartitionNames()

// Get services in a region
services, err := services.ServiceMetaForRegion("us-east-1")

```
#### CLI Installation

```bash
go install github.com/myerscode/aws-meta/cli@v0.113.0

```
#### Documentation

- [API Reference](https://github.com/myerscode/aws-meta/blob/main/docs/methods.md)
- [Partitions Package](https://github.com/myerscode/aws-meta/blob/main/docs/partitions.md)
- [Services Package](https://github.com/myerscode/aws-meta/blob/main/docs/services.md)
- [pkg.go.dev](https://pkg.go.dev/github.com/myerscode/aws-meta@v0.113.0)

### Changelog

#### Bug fixes

* 21b3e089fd70d816532e026ba3d872e39a8aaae5: fix(ci): open a PR for post-release docs updates (#7) (@oniice)
* 68515454386cb8fc582c23346a850d1eb3adad12: fix(ci): open a PR for the nightly data update (#5) (@oniice)

#### Others

* 203e276d2a95caec7acf2a7c248022015c157a04: chore(data): ⏳nightly AWS data update (2026-11-23) (#6) (@oniice)
* 777b9017784dd4c10aaf7ab4a64031386365c765: chore(data): ⏳nightly AWS data update (2026-11-24) (#8) (@oniice)
* aebb105116f8014b29e6687da883e47e88bea006: chore(data): ⏳nightly AWS data update (2026-11-25) (#9) (@oniice)
* f8551f79e03ce82ada01b97df10e25d3641963ba: chore(data): ⏳nightly AWS data update (2026-11-26) (#10) (@oniice)
* 8b909568715e9c12952a712cc73b6a8a271ec983: chore(data): ⏳nightly AWS data update (2026-11-28) (#11) (@oniice)

**Full Changelog**: https://github.com/myerscode/aws-meta/compare/v0.112.0...v0.113.0


---

This release was automatically generated from the latest AWS data.
