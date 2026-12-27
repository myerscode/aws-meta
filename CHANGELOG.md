# Changelog

All notable changes to this project will be documented in this file.

## v0.117.0 - 2026-12-27

### AWS Metadata v0.117.0

This release contains the latest AWS service, region, and partition data.

#### Go Library Usage

```bash
go get github.com/myerscode/aws-meta@v0.117.0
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
go install github.com/myerscode/aws-meta/cli@v0.117.0
```
#### Documentation

- [API Reference](https://github.com/myerscode/aws-meta/blob/main/docs/methods.md)
- [Partitions Package](https://github.com/myerscode/aws-meta/blob/main/docs/partitions.md)
- [Services Package](https://github.com/myerscode/aws-meta/blob/main/docs/services.md)
- [pkg.go.dev](https://pkg.go.dev/github.com/myerscode/aws-meta@v0.117.0)

### Changelog

#### Features

* 63c86759ed48abb92bf63914d0d18ec313d2fde3: feat(catalog): merge Builder Center capabilities into one dataset (#37) (@oniice)

#### Others

* 7f7f50e28991860fdca13288f3e7c2096b0ba6a5: chore(data): ⏳nightly AWS data update (2026-12-22) (#38) (@oniice)
* a7c3f927aff9c8885c480f6d439c0e3bd26b4399: chore(data): ⏳nightly AWS data update (2026-12-23) (#39) (@oniice)
* a1615f66cce74060b4ea1c97e483074665c99fdb: chore(data): ⏳nightly AWS data update (2026-12-24) (#40) (@oniice)
* 751c29b84593f13a24b30ea2f3c1d3b98236c159: chore(data): ⏳nightly AWS data update (2026-12-25) (#41) (@oniice)
* 62935e63fa32c6996be7450de162b16a391a64ab: chore(data): ⏳nightly AWS data update (2026-12-26) (#42) (@oniice)

**Full Changelog**: https://github.com/myerscode/aws-meta/compare/v0.116.0...v0.117.0


---

This release was automatically generated from the latest AWS data.

## v0.116.0 - 2026-12-20

### AWS Metadata v0.116.0

This release contains the latest AWS service, region, and partition data.

#### Go Library Usage

```bash
go get github.com/myerscode/aws-meta@v0.116.0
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
go install github.com/myerscode/aws-meta/cli@v0.116.0
```
#### Documentation

- [API Reference](https://github.com/myerscode/aws-meta/blob/main/docs/methods.md)
- [Partitions Package](https://github.com/myerscode/aws-meta/blob/main/docs/partitions.md)
- [Services Package](https://github.com/myerscode/aws-meta/blob/main/docs/services.md)
- [pkg.go.dev](https://pkg.go.dev/github.com/myerscode/aws-meta@v0.116.0)

### Changelog

#### Others

* 69bc8f30e767de0879ac95f4bab097c17782b00e: chore(data): ⏳nightly AWS data update (2026-12-15) (#29) (@oniice)
* d495e49a8819432ce83ae1608ce904a3b8502238: chore(data): ⏳nightly AWS data update (2026-12-16) (#30) (@oniice)
* 240ea398cd5e5e1e8f4bf4d749c9ed9ea1a219e0: chore(data): ⏳nightly AWS data update (2026-12-17) (#31) (@oniice)
* c94fe806f0887bd6c514680dcb28aa5ce89d1526: chore(data): ⏳nightly AWS data update (2026-12-18) (#32) (@oniice)
* 8014f33c1ac60574931a4e8a379e200166b128b7: chore(data): ⏳nightly AWS data update (2026-12-19) (#33) (@oniice)
* 12f8fea26c906497ddf7e0beafb014760e59d703: docs(readme): add light and dark banner (#34) (@oniice)
* 7f749c1dc0feb0491373f2ec15c9e70d14cb7a0c: docs(readme): remove title duplicated by banner (#35) (@oniice)

**Full Changelog**: https://github.com/myerscode/aws-meta/compare/v0.115.0...v0.116.0


---

This release was automatically generated from the latest AWS data.

## v0.115.0 - 2026-12-13

### AWS Metadata v0.115.0

This release contains the latest AWS service, region, and partition data.

#### Go Library Usage

```bash
go get github.com/myerscode/aws-meta@v0.115.0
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
go install github.com/myerscode/aws-meta/cli@v0.115.0
```
#### Documentation

- [API Reference](https://github.com/myerscode/aws-meta/blob/main/docs/methods.md)
- [Partitions Package](https://github.com/myerscode/aws-meta/blob/main/docs/partitions.md)
- [Services Package](https://github.com/myerscode/aws-meta/blob/main/docs/services.md)
- [pkg.go.dev](https://pkg.go.dev/github.com/myerscode/aws-meta@v0.115.0)

### Changelog

#### Bug fixes

* bd71d98cb22b962f8a878e9913d2b6c06a0daa16: fix(ci): run dependabot auto-merge on pull_request (#23) (@oniice)
* 8eb60aa4c89c70f9ce7ced579950b66c7d793e1b: fix(ci): run nightly auto-merge on pull_request (#21) (@oniice)
* edc65d4094a0557882b0a19fd23a52b0d8f5d6fc: fix(ci): run post-release auto-merge on pull_request (#22) (@oniice)

#### Others

* 4d429ac87ac360628a70b5ae83a893c4e0c8fdb6: chore(data): ⏳nightly AWS data update (2026-12-07) (#20) (@oniice)
* 448328316f18f5e02d329deaba9b92a6484e3dcb: chore(data): ⏳nightly AWS data update (2026-12-08) (#24) (@oniice)
* 31c99f6c7650de6b1835df2b06c8300bd522668c: chore(data): ⏳nightly AWS data update (2026-12-09) (#25) (@oniice)
* 9fad99f89cc4959b1385a0fe012faae771e0c3f4: chore(data): ⏳nightly AWS data update (2026-12-10) (#26) (@oniice)
* 7a165a6f145fa4b52f64be24ef995d2dd01e4c4a: chore(data): ⏳nightly AWS data update (2026-12-11) (#27) (@oniice)
* c688653953701138fe68ecf43c2c1bbc61935afd: ci(docs): publish docs site with Starlight (#19) (@oniice)

**Full Changelog**: https://github.com/myerscode/aws-meta/compare/v0.114.0...v0.115.0


---

This release was automatically generated from the latest AWS data.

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
