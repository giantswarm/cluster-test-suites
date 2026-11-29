package capvcd

import (
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"
)

// unsolicitedArpMinVersion is the first cluster-cloud-director version with the
// `internal.unsolicitedArp.enabled` value. Older versions reject it, as their values
// schema allows no unknown properties.
var unsolicitedArpMinVersion = semver.MustParse("9.5.0")

// unsolicitedArpValues makes nodes announce their IP address before kubeadm runs.
//
// The test clusters share their network with the management cluster, so a node
// created during an upgrade often gets the IP of a node removed seconds before. The
// gateway keeps mapping that IP to the removed node's MAC address for several
// minutes, the new node can't reach the API server load balancer and its join
// times out. The announcement makes the gateway update the mapping at once.
const unsolicitedArpValues = `internal:
  unsolicitedArp:
    enabled: true
`

// UpgradeValues returns the cluster values to add when upgrading to the given
// cluster-cloud-director version, or an empty string if that version doesn't know
// them. Only MAJOR.MINOR.PATCH is compared, so release candidates and dev builds
// count as their final release.
func UpgradeValues(clusterAppVersion string) (string, error) {
	v, err := semver.NewVersion(strings.TrimSpace(clusterAppVersion))
	if err != nil {
		return "", fmt.Errorf("unusable cluster-cloud-director version %q: %w", clusterAppVersion, err)
	}
	core := semver.New(v.Major(), v.Minor(), v.Patch(), "", "")
	if core.LessThan(unsolicitedArpMinVersion) {
		return "", nil
	}
	return unsolicitedArpValues, nil
}
