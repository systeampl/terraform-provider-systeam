package main

import (
	"context"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	systeam "github.com/systeampl/terraform-provider-systeam/internal/provider"
)

// version is set by GoReleaser (-X main.version={{.Version}}).
var version = "dev"

func main() {
	newProvider := func() provider.Provider {
		return systeam.NewWithUserAgent("terraform-provider-systeam/" + version)
	}
	err := providerserver.Serve(context.Background(), newProvider, providerserver.ServeOpts{
		Address: "registry.terraform.io/systeampl/systeam",
	})
	if err != nil {
		log.Fatal(err)
	}
}
