// Package buildinfo holds values that can be overridden at build time with
// -ldflags "-X github.com/besoeasy/AppImage/internal/buildinfo.Name=value".
package buildinfo

const RepositoryURL = "https://github.com/besoeasy/AppImage"

var (
	// Version is the client version, for example "0.1.0". Development builds
	// keep "dev" and skip self-update.
	Version = "dev"

	CatalogURL       = "https://raw.githubusercontent.com/besoeasy/AppImage/main/dist/index.json"
	CatalogPublicKey = "t+L5NOcQUQPMSFKdsVUUYNJ4OREDg67pvnng9L8eZP0="

	ReleaseManifestURL = "https://github.com/besoeasy/AppImage/releases/latest/download/release.json"
	ReleasePublicKey   = "bAWysmnbauseTRwleIukmtMpyebQ+LmnX+caGP31lEc="
)
