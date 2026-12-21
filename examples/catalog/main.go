// Example: look up one service in the merged catalog.
package main

import (
	"fmt"
	"log"

	"github.com/myerscode/aws-meta/pkg/catalog"
)

func main() {
	svc, err := catalog.Service("S3")
	if err != nil {
		log.Fatal(err)
	}
	where, err := catalog.ServiceAvailability("S3")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%s (%s)\n", svc.Name, svc.ID)
	fmt.Printf("  available in %d regions\n", len(where.Available))
	fmt.Printf("  planned in %v\n", where.Planned)

	version, _ := catalog.DataVersion()
	fmt.Printf("data from botocore %s\n", version)
}
