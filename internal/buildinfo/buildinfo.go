// Package buildinfo holds values that can be overridden at build time with
// -ldflags "-X github.com/besoeasy/AppImage/internal/buildinfo.Name=value".
package buildinfo

const RepositoryURL = "https://github.com/besoeasy/AppImage"

var (
	CatalogURL       = "https://raw.githubusercontent.com/besoeasy/AppImage/main/dist/index.json"
	CatalogPublicKey = "t+L5NOcQUQPMSFKdsVUUYNJ4OREDg67pvnng9L8eZP0="
)
