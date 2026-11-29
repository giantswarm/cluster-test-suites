package upgrade

import (
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:staticcheck

	"github.com/giantswarm/cluster-test-suites/v7/internal/capvcd"
	"github.com/giantswarm/cluster-test-suites/v7/internal/common"
	"github.com/giantswarm/cluster-test-suites/v7/internal/state"
	"github.com/giantswarm/cluster-test-suites/v7/internal/timeout"
	"github.com/giantswarm/cluster-test-suites/v7/internal/upgrade"
)

var _ = Describe("Basic upgrade test", Ordered, func() {
	BeforeEach(func() {
		// Set the timeout for `ClusterReady` check to 40 minutes when upgrading the cluster
		state.SetTestTimeout(timeout.ClusterReadyTimeout, time.Minute*40)
	})
	// it is better to get defaults at first and then customize
	// further changes in defaults will be effective here.
	cfg := upgrade.NewTestConfigWithDefaults()
	cfg.ControlPlaneNodesTimeout = 30 * time.Minute
	cfg.WorkerNodesTimeout = 30 * time.Minute
	// Nodes created during the upgrade announce their IP, see capvcd.UpgradeValues.
	cfg.UpgradeValuesFn = capvcd.UpgradeValues

	upgrade.Run(cfg)

	// Finally run the common tests after upgrade is completed
	ccfg := common.NewTestConfigWithDefaults()
	// No autoscaling on-prem
	ccfg.AutoScalingSupported = false
	// Disabled until https://github.com/giantswarm/roadmap/issues/1037
	ccfg.GatewayAPISupported = false
	ccfg.IgnoredRestartedPodsLabelFilters = common.LabelFilter{
		// The Cloud Director CSI controller logs in to Cloud Director at start and exits
		// if it can't. While the cluster comes up, cluster DNS isn't serving yet, so it
		// restarts a few times before it runs. Its pod outlives upgrades, so the upgrade
		// suite sees those restarts too.
		// See https://github.com/giantswarm/giantswarm/issues/39351.
		"app": []string{"csi-vcd-controllerplugin"},
	}
	common.Run(ccfg)
})
