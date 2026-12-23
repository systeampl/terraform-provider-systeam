package shim

import (
	"github.com/hashicorp/terraform-plugin-framework/provider"
	internal "github.com/systeampl/terraform-provider-systeam/internal/provider"
)

// New returns a new instance of the SysTeam provider.
// This package exists to re-export the provider constructor from internal/provider
// so that external modules (like the Pulumi bridge) can access it.
func New() provider.Provider {
	return internal.New()
}

// NewWithUserAgent returns the provider with a caller-specific product token
// in the User-Agent header, e.g. "pulumi-systeam/0.5.3".
func NewWithUserAgent(userAgent string) provider.Provider {
	return internal.NewWithUserAgent(userAgent)
}
