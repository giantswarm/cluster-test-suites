# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [7.14.0] - 2026-12-24

### Added

- Report how often pods of the workload cluster got no IP at first (`POD_IP_ERRORS`), without failing the test suite.

### Fixed

- Turn off the Ingress of the scale test on EKS, as on CAPA. When the gateway API test failed, the AWS Load Balancer Controller stayed installed and refused the Ingress, so the scale test failed too.
- Keep a partial `crust-gather` snapshot when all attempts hit the deadline, instead of replacing it with one that has no pod logs.
- Pull the image of the `crust-gather` debug pods from `gsoci.azurecr.io` instead of Docker Hub. Clusters in China can't pull from Docker Hub reliably, and collecting the node logs fails when the pods don't start.

## [7.13.0] - 2026-12-24

### Changed

- Bump `crust-gather` to `0.18.2`. A collection that hits its `--duration` deadline now writes and pushes what it already gathered, instead of discarding the whole archive.
- Renovate updates the `crust-gather` version in the `Dockerfile`.
- Update Go dependencies, including Cluster API to `v1.15.1`, `ginkgo` to `v2.38.0` and `clustertest` to `v5.6.8`.
- The test binaries are compiled in their own CI job with a Go build cache instead of in the `Dockerfile`, and without debug data, to build the container image faster.
- The CI job passes the test binaries to the image build as one `zstd` archive, which is faster and smaller than separate files.

### Fixed

- Keep the VPN proxy for a cluster whose API server endpoint is a public DNS name pointing at a private address. The endpoint name is now resolved, and every returned address is checked against the RFC1918 ranges. A name that no longer resolves falls back to a short list of domains known to serve private addresses. Azure private clusters, such as the ones in the `capz-private` and `capv-on-capz` suites, could not produce a `crust-gather` snapshot without this.

## [7.12.0] - 2026-12-23

### Changed

- The EKS standard suite runs the cluster with authentication mode `API`, so nodes, Karpenter nodes and the tests only reach the cluster through EKS access entries.

## [7.11.0] - 2026-12-15

### Changed

- The kube-system network policy drop check also runs on AKS with Advanced Container Networking Services, which labels drops by pod.

### Fixed

- EKS upgrade tests no longer fail when a release only changes the Kubernetes patch version. That changes the generation of the control plane resource, but EKS only knows minor versions, so no control plane update starts.

## [7.10.1] - 2026-12-10

### Changed

- The kube-system network policy drop check ignores ICMP and one-off bursts of drops.

## [7.10.0] - 2026-12-10

### Changed

- Update `cluster-standup-teardown` to v6.2.0, which collects Hubble flow metrics on test clusters.

### Added

- Check that network policies drop no traffic to or from `kube-system`, using Hubble flow metrics. Skipped on clusters that don't collect them.

### Fixed

- AKS BYO CNI: Ignore restarts of the Cilium `hubble-generate-certs` Job pods.
- Apply all label filters of the restarting pods test. Only one of them was applied, so excluded pods such as the Azure Workload Identity webhook could still fail it.

## [7.9.5] - 2026-12-02

### Fixed

- Scale test: Use its own OCIRepository instead of sharing `<cluster>-hello-world-chart` with the hello world gateway test. That test deletes the OCIRepository in its last step, the scale test started in the same second and found it still terminating, so nothing was created and the scale HelmRelease waited 5 minutes for a source that no longer existed.

## [7.9.4] - 2026-11-29

### Changed

- CAPVCD: Ignore restarts of the Cloud Director CSI controller pod in the restarting pods check. It exits when it can't log in to Cloud Director at start, which happens while cluster DNS isn't serving yet.

## [7.9.3] - 2026-11-29

### Fixed

- CAPVCD upgrade suites: Enable `internal.unsolicitedArp.enabled` when upgrading to cluster-cloud-director 9.5.0 or newer, so nodes created during the upgrade announce their IP before joining. A new node often gets the IP of a node removed seconds before, the gateway keeps the removed node's MAC address for that IP for several minutes, and the join timed out after 5 minutes. Older versions don't know the value, so it is added at the upgrade instead of in the test values.

## [7.9.2] - 2026-11-28

### Changed

- CAPV: Ignore restarts of the vSphere CSI controller pod in the restarting pods check. Its containers restart a few times when the API server cannot reach the Kyverno webhook while nodes roll.

## [7.9.1] - 2026-11-27

### Fixed

- Standard suites: Drop trivy from the dependencies of trivy-operator in the form the security-bundle of the release under test accepts. security-bundle 2.5.0 turned `dependsOn` into a map and rejects the list the test values had, so the bundle and everything depending on `kyverno-crds` was never installed.

## [7.9.0] - 2026-11-23

### Added

- CAPA: Add `clusterwide-deny` suite, which creates the cluster with the network-policies clusterwide deny on and runs the common checks under it. Releases with network-policies older than 0.6.0 skip it before a cluster is built.
- Report Trivy Operator compliance benchmark findings (CIS, NSA, PSS) from the workload cluster in the common test suite. Report-only: findings are logged but never fail the suite, and the check skips gracefully when the security-bundle or trivy-operator compliance scanning is not enabled.
- Enable trivy-operator with cluster compliance scanning in the test cluster values of the capa, capz, capv, capvcd, capmox and eks standard suites (AKS is left out for now) so the compliance spec gets findings to report. The trivy server app and the vulnerability scanner stay disabled (not needed for compliance reports), and the compliance cron is tightened to every 5 minutes so reports are available within the test window.
- eks/standard: Run the security-bundle app checks. The `SecurityBundleInstalled = false` flag was stale — EKS releases ship the security-bundle.
- CAPZ: Enable autoscaling tests for releases with autoscaling support (v35.2.1+ on v35, v36.1.1+ on v36, and v37+).
- eks: Add a Karpenter node pool to the standard suite and enable the scale test, with a fixed-size managed node group so that only Karpenter can add nodes.
- eks/standard: Run the observability-bundle, metrics, cert-manager, and Gateway API tests, since EKS releases from v36.1.0 ship these apps.
- eks/upgrade: Run the observability-bundle, security-bundle, metrics, cert-manager, and Gateway API tests. EKS releases from v34.0.1 on ship these apps.
- eks: Deploy `aws-lb-controller-bundle` in the Gateway API tests, since the Envoy Service of the Gateway uses the `service.k8s.aws/nlb` load balancer class, which only the AWS Load Balancer Controller serves.

### Changed

- Skip Karpenter-backed MachinePools in the "all machine pools ready and running" check, since they have zero replicas while no pods are pending.
- Report why the `giantswarm-default` Gateway is not Programmed, and log its Envoy Services, Deployments, and GatewayClasses if the check times out.
- CAPZ: Set `replicas: 2` on the default node pool when the cluster is created with a release without autoscaling support.
- Go: Update dependencies.

### Removed

- Remove the `ExternalDnsSupported` test config toggle, which no test reads.

### Fixed

- Expect between `minSize` and `maxSize` worker nodes for an autoscaled node pool even if it also sets `replicas`, since the cluster autoscaler may scale it down to `minSize`

## [7.8.1] - 2026-11-02

### Changed

- Go: Update dependencies.

## [7.8.0] - 2026-10-29

### Added

- AKS: Add `byo-cni` suite for clusters that run Giant Swarm's Cilium with AKS BYO CNI.
- AKS: Add `overlay-acns` suite for Azure CNI Overlay with custom pod and service CIDRs and ACNS.

### Removed

- Remove unused `default-apps_values.yaml` files.

## [7.7.5] - 2026-10-25

### Changed

- Go: Update dependencies.

## [7.7.4] - 2026-10-20

### Changed

- Go: Update dependencies.
- CAPA: Use `c6g.xlarge` to mitigate [flatcar/Flatcar#2446](https://github.com/flatcar/Flatcar/issues/2446).

## [7.7.3] - 2026-10-16

### Changed

- Go: Update `cluster-standup-teardown` to v6.1.1.

## [7.7.2] - 2026-10-14

### Changed

- Gateway e2e: Check the `gateway-api-bundle` v2 child HelmReleases instead of Apps.

## [7.7.1] - 2026-10-14

### Changed

- Docs: Update links.
- Allow ignoring restarted pods by label selector.
- Ignore restarts of Azure Workload Identity webhook.
- Fail `entrypoint.sh` when the given path contains no test suite, instead of running every provider's suites.
- Remove the leftover `providers/capa/karpenter` test data. The suite was merged into `capa/standard`.

## [7.7.0] - 2026-10-13

### Changed

- Cluster Builder: Rework instance sizing.

## [7.6.2] - 2026-10-12

### Changed

- Go: Update dependencies.

## [7.6.1] - 2026-10-01

### Changed

- Go: Update dependencies.

## [7.6.0] - 2026-09-30

### Changed

- The `cluster values` spec now looks up the cluster DNS Service by a provider-specific name
  (`TestConfig.DNSServiceName`, defaulting to `coredns`). AKS ships its own managed DNS add-on,
  where the Service is named `kube-dns`.
- aks: Raise the timeouts for cluster creation and deletion — node readiness during standup
  (40m), the `Cluster Available` condition (40m), the post-upgrade worker node check (30m) and
  the `AfterSuite` teardown (90m).
- Suites can now override the `AfterSuite` teardown timeout via `suite.WithTeardownTimeout`
  (default remains 1h).
- aks: The AKS test cluster now comes up with a single `System` node pool, following the removal of
  the extra `User` pool from the cluster builder defaults in `cluster-standup-teardown` v6.0.8. Both
  AKS suites now wait for 1 worker node instead of 2.
- Go: Update dependencies.
- Go: Update `cluster-standup-teardown` to v6.0.9.

## [7.5.4] - 2026-09-02

### Added

- Add a `cluster values` spec asserting that the `clusterDNSIP` emitted into `<cluster>-cluster-values`
  matches the live `coredns` Service `ClusterIP` and `chart-operator`'s `dnsConfig.nameservers[0]`.

### Changed

- Go: Update dependencies.

## [7.5.3] - 2026-08-27

### Changed

- capa/china: disable hello world gateway API tests.

## [7.5.2] - 2026-08-22

### Changed

- Go: Update dependencies.

## [7.5.1] - 2026-08-21

### Changed

- crust-gather: retry cluster snapshot collection up to 3 times so a transient connect error, API 429, or a resource that gets replaced mid-collection no longer discards an otherwise-complete WC or MC archive. If all retries fail, make one final attempt without pod logs so a persistently unreachable node yields a resource/events-only archive instead of nothing.
- Bump crust-gather to v0.17.0.
- Go: Update dependencies.

## [7.5.0] - 2026-08-06

### Changed

- Go: bump cluster-standup-teardown to v6.0.3.

## [7.4.0] - 2026-07-26

### Added

- Add support for the `aks` (Azure managed clusters) cluster provider, with `standard` and `upgrade` test suites.
- Integrate crust-gather to automatically collect cluster snapshots (WC and MC) when tests fail, pushing them to an OCI registry for offline debugging.

### Changed

- Improve test resilience: retry transient API calls in setup (`BeforeEach`) blocks instead of failing on a single blip, and add targeted `FlakeAttempts` to specs that depend on inherently-external systems (DNS, HTTPS, Teleport, Mimir).
- Right-size the tightest timeouts (bundle-app checks 90s → 5m, cluster connection 1m → 3m, gateway app readiness 3m → 5m), all overridable via the `timeout` package.
- Go: Update dependencies.

### Fixed

- Stop hiding real failures behind false `Skip`s: bundle app/HelmRelease existence checks no longer treat a transient API error as "absent", and the control-plane rolling-update check no longer skips when a fast controller completes the roll before the in-progress condition is observed.

## [7.3.0] - 2026-07-02

### Changed

- Hello Gateway: Support cert-manager and ExternalDNS to be HelmReleases.


## [7.2.2] - 2026-06-18

### Changed

- CAPA/Upgrade: Do not pass cluster name and organization to Hello World.

## [7.2.1] - 2026-06-18

### Changed

- CAPA/Upgrade: Pass organization as extra value.

## [7.2.0] - 2026-06-16

### Added

- `suite.SetupWithOptions` plus a `suite.WithExtraClusterValues(fn)` functional option, so a suite can append extra cluster-values YAML on top of `./test_data/cluster_values.yaml` based on runtime conditions (e.g. release version). The existing `suite.Setup` signature is unchanged.
- CAPA standard suite: add an ASG-based ARM/Graviton node pool (`np-arm64`, `m7g.xlarge`) alongside the existing amd64 pools. It is tainted `kubernetes.io/arch=arm64:NoSchedule` so amd64-only workloads stay on the amd64 pools.
- Add a temporary `ARMNodePoolEnabled` suite config flag. When set, the basic pod health checks ("Running state" and "restarting pods") exclude `net-exporter` and `cert-exporter-daemonset`, whose released app versions aren't multi-arch yet and crashloop on arm64 nodes. Enabled for the CAPA standard suite; to be removed once release v35 ships the multi-arch versions.

### Changed

- Explicitly request the `latest` provider cluster chart when building a cluster, unless the cluster app version is pinned via `E2E_OVERRIDE_VERSIONS`. This keeps daily Cluster Test Suites running against the latest chart after clustertest stopped bumping the release's pinned cluster app version by default (giantswarm/clustertest#730).
- CAPA standard suite: gate the ARM/Graviton node pool (and the `ARMNodePoolEnabled` exporter exclusions) on `E2E_RELEASE_VERSION >= v35.0.0`. The `architecture` / `instanceType` fields require cluster-aws 8.5.0+, but `/run release-test-suites` always pulls the latest cluster-test-suites — so without a gate, release PRs on older lines (v33.x, v34.x) failed (example: giantswarm/releases#2315). Conservative default: empty / unparseable `E2E_RELEASE_VERSION` skips ARM. Moved the arm-specific values into `test_data/cluster_values_arm.yaml`, loaded conditionally via the new `suite.WithExtraClusterValues` option.
- Dockerfile: cross-compile instead of emulating for multi-arch builds.
- Gateway e2e: verify child apps (`gateway-api-crds`, `envoy-gateway`, `gateway-api-config`) are ready after the bundle HelmRelease deploys.
- Gateway e2e: attach `CertificatesNotReady` and `ExternalDNSIssues` failure handlers to certificate and DNS steps for better failure diagnostics.

### Removed

- Remove the ingress-nginx hello-world test (`runHelloWorld`) and `IngressNginxSupported` config flag; permanently disabled and never enabled by any provider.

## [7.1.0] - 2026-05-21

### Changed

- Basic connectivity tests now use `Eventually` with a 1-minute timeout and 5-second polling instead of `FlakeAttempts`. `FlakeAttempts` retries with no delay, so on transient DNS/connection failures all attempts would burn through in milliseconds before the underlying condition had a chance to clear.

### Fixed

- Pin `nginx-unprivileged` image tag to `1.31-alpine` in PVC storage test. The image had no `:latest` tag in `gsoci.azurecr.io`, causing the pod to fail with `ErrImagePull` and the test to time out across all providers.

## [7.0.1] - 2026-05-08

### Changed

- Go: Update dependencies.

## [7.0.0] - 2026-05-05

### Changed

- Go: Update `clustertest` to v5.0.0 & `cluster-standup-teardown` to v6.0.0.

## [6.4.0] - 2026-05-04

### Changed

- Go: Update dependencies.

## [6.3.0] - 2026-04-16

### Added

- Add support for `capmox` provider tests (disabled by default).
- Support both App-CR and HelmRelease-based default apps in e2e assertions. Detection is presence-based (no hardcoded version constant): each App-CR assertion block checks whether the relevant resource exists on the MC and `Skip()`s with a clear message if it doesn't, deferring to the HelmRelease sibling. Likewise, each HelmRelease-bundle assertion skips when the HelmRelease doesn't exist, deferring to the App-CR sibling. `hello.go`'s cert-manager / external-dns preconditions use a new `WaitAppOrHelmReleaseReady` helper that polls both kinds and succeeds as soon as either is Ready.

## [6.2.0] - 2026-04-01

### Changed

- Switch hello-world and scale-hello-world tests from App CR to HelmRelease to avoid values-schema-violation errors caused by chart-operator injecting additional properties.

## [6.1.0] - 2026-03-19

### Changed

- Increase PVC binding timeout from 1m to 5m.
- Increase cert-manager ClusterIssuer timeout from 2m to 5m and polling from 1s to 5s.
- Increase observability-bundle and security-bundle app detection timeout from 30s to 90s and polling from 50ms to 5s.
- Make mimir metrics, PVC binding, cert-manager, and bundle app timeouts configurable via the timeout package.

## [6.0.0] - 2026-03-19

### Changed

- Migrate from CAPI v1beta1 to v1beta2 (`sigs.k8s.io/cluster-api` v1.12.3) and bump `clustertest` from v3 to v4.0.0.
- Bump `cluster-standup-teardown` from v4 to v5.0.0.

## [5.0.0] - 2026-03-17

### Changed

- Merge CAPA standard and karpenter test suites into a single standard suite with mixed node pools (1 ASG + 1 Karpenter). This better reflects production usage and eliminates a separate test suite.

### Removed

- Remove `capa/karpenter` test suite (merged into `capa/standard`).

### Added

- Add support for EKS provider upgrade tests. It will now detect if the control plane has been updated.

## [4.1.0] - 2026-03-03

### Changed

- Handle `first_previous_major` in upgrade skip logic alongside `previous_major`.

## [4.0.3] - 2026-02-25

### Changed

- Go: Update `cluster-standup-teardown` to v4.1.2.

## [4.0.2] - 2026-02-18

### Fixed

- Adjust `eks` provider detection logic to fix the upgrade test suites.

## [4.0.1] - 2026-02-17

### Changed

- Go: Update dependencies.
- Go: Update `clustertest` to v3.1.3 & `cluster-standup-teardown` to v4.1.1.

## [4.0.0] - 2026-02-10

### Added

- Add `CertManagerSupported`, `ObservabilityBundleInstalled` and `SecurityBundleInstalled` configuration options to control bundle app testing and introduce `NewTestConfigWithDefaults()` constructor for simplified test configuration.

### Changed

- Refactored `common.RunApps` to accept the full `TestConfig` struct instead of individual boolean parameters for better extensibility.
- Use the `giantswarm-garm-wc-e2e` garm for WC e2e testing on `garm`

## [3.1.0] - 2026-01-22

### Changed

- Improve node roll detection reliability by tracking node UIDs and creation timestamps to detect node replacements and distinguish scale-up events from actual rolls.

## [3.0.0] - 2026-01-08

### Changed

- Simplified default apps checks in tests - all providers now use unified cluster apps that deploy default apps directly.
- Removed `UsesUnifiedClusterApp()` conditional checks from `apps.go` and `upgrade.go`.
- Simplified `getDefaultAppsSelector()` to always use unified app labels.
- Update `clustertest` to v3.1.0 with breaking changes removing default-apps support and deprecated parameters.
- Update `cluster-standup-teardown` to v4.0.0 with removal of default-apps values files and interface changes.

## [2.7.1] - 2025-12-18

### Fixed

- Fix node roll detection race condition on single control plane node providers by adding a polling loop.

## [2.7.0] - 2025-12-17

### Changed

- Polling for node roll detection to fix race condition on single control plane node providers.

## [2.6.3] - 2025-12-16

### Changed

- Go: Update `cluster-standup-teardown` to v2.3.4. ([#880](https://github.com/giantswarm/cluster-test-suites/pull/880))

## [2.6.2] - 2025-12-15

### Fixed

- In the test that asserts pods are not restarting, combine all filter labels into a single label selector string using Kubernetes set-based selector syntax with OR logic.

## [2.6.1] - 2025-12-15

### Changed

- Go: Update dependencies.

## [2.6.0] - 2025-12-11

### Added

- Call LLM when `BeforeSuite` fails to provision a cluster to investigate what happened.

## [2.5.0] - 2025-12-04

### Changed

- Excluding karpenter pods from test that make sure pods are not restarting too many times because karpenter is deployed using a HelmRelease, and its pods run on the control plane. Because of this the pod is scheduled pretty early in the cluster creation process. Meanwhile, IRSA resources are getting created, but it takes a while. karpenter uses IRSA and can't run until IRSA is ready. Eventually, IRSA is ready, and the pod works normally.

## [2.4.2] - 2025-12-02

### Changed

- Update `cluster-standup-teardown` to `v2.3.2` to remove container registries secret from App configuration.

## [2.4.1] - 2025-11-27

### Changed

- Go: Update dependencies.

## [2.4.0] - 2025-11-26

### Added

- Add LLM failure handler to investigate failures in tests.

## [2.3.0] - 2025-10-29

### Changed

- Re-enable EKS tests.

## [2.2.0] - 2025-10-23

### Changed

- Updated `cluster-standup-teardown` to `v2.2.2` with changes to karpenter CAPA cluster configuration.
- Go: Update dependencies.

## [2.1.1] - 2025-10-16

### Fixed

- Update `clustertest` to v2.1.1 to fix tests for EKS clusters.

## [2.1.0] - 2025-10-16

### Changed

- Update `clustertest` to v2.1.0 to support EKS tests.

## [2.0.2] - 2025-10-10

### Changed

- Go: Update dependencies.

## [2.0.1] - 2025-10-09

### Changed

- Go: Update dependencies.

## [2.0.0] - 2025-10-08

### Changed

- Use api version `v2` when querying Helm custom resources.

## [1.99.0] - 2025-10-02

### Added

- Show `HelmReleases` status when testing cluster fails to get ready during the setup.

## [1.98.0] - 2025-09-16

### Added

- Added CAPA karpenter tests.

### Changed

- Don't rely on workers having labels. Instead, filter by nodes not having the control plane label.

## [1.97.1] - 2025-08-30

### Fixed

- Fix node roll detection test to properly handle boolean values.

## [1.97.0] - 2025-08-30

### Changed

- Added logging for automatic node roll detection.

## [1.96.1] - 2025-08-29

### Fixed

- Skip standard upgrade test if no previous release is found in the same major version.

## [1.96.0] - 2025-08-29

### Added

- Add automatic node roll detection to upgrade tests. Test reports will now include whether a release upgrade caused nodes to be rolled.

## [1.95.6] - 2025-08-28

### Changed

- Go: Update dependencies.

## [1.95.5] - 2025-08-23

### Changed

- Go: Update dependencies.

## [1.95.4] - 2025-08-19

### Fixed

- Go: Fix import.

## [1.95.3] - 2025-08-19

### Fixed

- Refactored `AfterSuite` cleanup logic to rely on a single, universal check for uninitialized cluster objects.

## [1.95.2] - 2025-08-19

### Fixed

- Fix AfterSuite panic when upgrade tests are skipped for first major releases by ensuring context is properly initialized before any skip logic.

## [1.95.1] - 2025-08-19

### Fixed

- Fix `Setup` function to properly handle the case where the first release of a new major version is being tested.

## [1.95.0] - 2025-08-19

### Changed

- Bump `clustertest` to [v1.39.0](https://github.com/giantswarm/clustertest/releases/tag/v1.39.0) to skip previous major upgrade testing when releasing the first version of a new major.

## [1.94.0] - 2025-08-14

### Added

- Enhanced upgrade test logic to automatically resolve release versions when `E2E_OVERRIDE_VERSIONS` is not set, including support for "previous_major" magic value resolution.

## [1.93.0] - 2025-08-13

### Changed

- Go: Update dependencies.

## [1.92.1] - 2025-08-07

### Changed

- Go: Update dependencies.

## [1.92.0] - 2025-07-30

### Changed

- Update `capv-on-capa` to use the new `garm` management cluster.
- Go: Update dependencies.

## [1.91.0] - 2025-07-10

### Changed

- Updated `cluster-standup-teardown` with changes to private CAPA cluster configuration.

## [1.90.0] - 2025-06-27

### Added

- HelmRelease testing to ensure all HelmReleases are successful, similar to existing App CR testing

## [1.89.0] - 2025-06-27

### Changed

- Include Cilium in metrics test.
- Updated `cluster-standup-teardown` with changes to `instanceWarmup` for CAPA worker nodes
- Excluded checking of `cluster-autoscaler` as part of the pod restarts test case.

## [1.88.0] - 2025-05-30

### Fixed

- Fix linting issues.

### Changed

- Disable node-termination-handler in CAPA tests. See [giantswarm/giantswarm#32656](https://github.com/giantswarm/giantswarm/issues/32656)
- Change `apiserver_flowcontrol_request_concurrency_limit` to `apiserver_flowcontrol_nominal_limit_seats`. This metric name is dropped in Kubernetes `v1.31`.

## [1.87.2] - 2025-03-08

### Changed

- Fix metric test by setting the expected tenant in the Mimir query.

## [1.87.1] - 2025-02-25

### Changed

- Basic: Increase connection check flake attempts. ([#625](https://github.com/giantswarm/cluster-test-suites/pull/625))

## [1.87.0] - 2025-02-20

### Changed

- Metrics: Replace deprecated `pod_scheduling_duration_seconds` by `scheduling_attempt_duration_seconds`.

## [1.86.0] - 2025-01-22

### Changed

- Bump `cluster-standup-teardown` to `v1.29.0`, which increases the timeout when creating clusters.

## [1.85.0] - 2025-01-21

### Fixed

- Ensure the storage test waits until PV has been fully deleted

### Added

- Attempt to delete any remaining PVs during `AfterSuite` before the cluster itself is removed to try to avoid leaving cloud volumes behind.
- Show debug info if `Deployment` with private ECR image failed

### Changed

- Updated `cluster-standup-teardown` to stop using spot instances for CAPA WCs

## [1.84.0] - 2025-01-17

### Changed

- Refactored the storage test with the following changes:
  - Split into individual it block for more fine-grained failures
  - Added logging to show progress of tests while running
  - Ensured the PersistentVolume is deleted before continuing to ensure we don't accidentally leave behind disks

## [1.83.1] - 2025-01-09

### Fixed

- Bump `clustertest` to [v1.32.1](https://github.com/giantswarm/clustertest/releases/tag/v1.32.1) to fix timeout not being respected during `AfterSuite`.

## [1.83.0] - 2025-01-07

### Added

- Added a new test case to check for pods CrashLooping

### Changed

- Re-enable `capv-on-capa` and `capv-on-capz` tests

## [1.82.0] - 2024-12-11

### Changed

- Bump `cluster-standup-teardown` to v1.27.4 to use lower lifecycle hooks heartbeat timeout to allow spot instances to terminate more quickly (CAPA)

## [1.81.0] - 2024-11-29

### Added

- Attempt to get the owner team of any failing Apps and report them with test failures for use in notifications

### Fixed

- Set responsible teams for observability-bundle and security-bundle test cases

## [1.80.0] - 2024-11-25

### Added

- Introduced a new `SetResponsibleTeam` function to annotate test cases with the team responsible for their functionality passing.

## [1.79.0] - 2024-11-19

### Changed

- Increase CAPVCD `ClusterReady` timeout to 40Min

## [1.78.0] - 2024-11-19

### Changed

- Set CAPVCD `ClusterReady` timeout to 25Min in basic test

## [1.77.0] - 2024-11-19

### Changed

- Allow to override `ClusterReady` timeout for cluster upgrade test
- Set CAPVCD `ClusterReady` timeout to 25Min in upgrade test

## [1.76.4] - 2024-11-14

### Changed

- Skip `capv-on-capa` and `capv-on-capz` tests until we can figure out VPN routing to the new vSphere provider
- Bump `cluster-standup-teardown` to v1.27.3 to update CAPV cluster values for the new vSphere provider

## [1.76.3] - 2024-11-08

### Changed

- Marked the EKS tests as skipped / pending until we re-focus on them again

## [1.76.2] - 2024-11-07

### Changed

- Updated `cluster-standup-teardown` to 1.27.2
- Updated `cluster-test` to 1.30.2

## [1.76.1] - 2024-11-07

### Changed

- Updated `cluster-standup-teardown` to 1.27.1
- Updated `cluster-test` to 1.30.1

## [1.76.0] - 2024-11-07

### Changed

- Updated `cluster-standup-teardown` to 1.27.0
- Updated `cluster-test` to 1.30.0

## [1.75.1] - 2024-10-31

### Changed

- Updated `cluster-standup-teardown` to 1.26.1

## [1.75.0] - 2024-10-22

### Changed

- Updated `clustertest` and `cluster-standup-teardown` to support `cluster-cloud-director` as a unified app

## [1.74.0] - 2024-10-15

### Added

- Debug the Cluster CR status when the workload cluster fails to standup correctly during `BeforeSuite`

### Fixed

- Updated `clustertest` to include latest supported Release providers

## [1.73.0] - 2024-10-11

### Changed

- Bumped `cluster-standup-teardown` to v1.25.7 to update the values used for CAPV and CAPVCD clusters.
- Bumped `sigs.k8s.io/cluster-api` to v1.8.4
- Bumped `github.com/cert-manager/cert-manager` to v1.16.1

### Fixed

- Bumped `cluster-standup-teardown` to v1.25.5 to add proxy vars to CAPVCD test values
- Bumped `clustertest` to `v1.27.3` to include Provider fix when loading existing workload cluster

## [1.72.0] - 2024-10-08

### Added

- Added test to CAPA test suites to test pulling private images from ECR
- Extra failure handlers to some of the basic tests

## [1.71.2] - 2024-09-26

### Changed

- Upgraded `cluster-standup-teardown` to add name property to the capvcd test values

## [1.71.1] - 2024-09-24

### Changed

- Upgraded `cluster-standup-teardown` to remove node classes from capvcd test values

## [1.71.0] - 2024-09-23

### Changed

- Moved common functions into `clustertest` to share between repos

## [1.70.1] - 2024-09-19

### Fixed

- Update `clustertest` with GitHub latest release fix

## [1.70.0] - 2024-09-17

### Changed

- Upgraded Go to v1.23.1 and updated all modules to match

## [1.69.0] - 2024-09-06

### Changed

- Use dedicated AWS Accounts for the different CAPA test suites (Private, EKS and "normal")

## [1.68.0] - 2024-09-06

### Fixed

- Updated clustertest with fix for version prefix on releases

## Changed

- Updated all dependencies to latest versions

## [1.67.0] - 2024-08-27

### Added

- Updated `clustertest` with support for unified cluster-vsphere app.

## [1.66.1] - 2024-08-23

### Fixed

- Output some debug logging when Cluster fails to standup during `BeforeSuite`

## [1.66.0] - 2024-08-22

### Added

- Added support for private CAPZ tests.

### Changed

- Updated `cluster-standup-teardown` to latest to make use of private CAPZ cluster builder.

## [1.65.0] - 2024-08-19

### Added

- CAPV on CAPA tests.

### Changed

- Updated `clustertest` and `cluster-standup-teardown` to latest to make use of Teleport kubeconfig if available

## [1.64.0] - 2024-08-16

### Changed

- Updated all modules to latest (including support for Kubernetes v1.31)

### Fixed

- Replace `containerdVolumeSizeGB` and `kubeletVolumeSizeGB` with `libVolumeSizeGB` (from cluster-standup-teardown upgrade)

## [1.63.1] - 2024-08-08

### Fixed

- Upgraded `clustertest` to include fix for correctly handling Releases version prefixes.

## [1.63.0] - 2024-08-06

### Changed

- Skip rolling update control plane tests if the control plane resource did not change
- Updated dependencies `clustertest`, `cluster-standup-teardown` and `teleport` to latest.

## [1.62.1] - 2024-07-26

### Fixed

- Bump cluster-standup-teardown and clustertest with latest releases SDK to correctly get latest release

## [1.62.0] - 2024-07-24

### Changed

- Re-enabled `capa-private` tests because EC2 user data limit issue should be solved now that we store Ignition bootstrap data in S3 ([issue](https://github.com/giantswarm/roadmap/issues/3442))

## [1.61.1] - 2024-07-23

### Fixed

- Bump releases SDK to actually handle Azure

## [1.61.0] - 2024-07-23

### Changed

- Bumped `clustertest` and `cluster-standup-teardown` to support Releases with CAPZ

## [1.60.0] - 2024-07-22

### Added

- A framework for overriding default timeouts used by test cases. Introduces a new `timeout` internal package and new functions on the `state` that allows getting and setting a custom timeout per test suite.

### Changed

- Update `cluster-standup-teardown` to `v0.15.0`

## [1.59.0] - 2024-07-09

### Changed

- Updated `cluster-standup-teardown` to the latest release.

## [1.58.0] - 2024-07-08

### Added

- Added failure handling for Deployment, StatefulSet and DaemonSet not having expected number of ready replicas
- Updated `clustertest` to include logs when debugging failing pods

## [1.57.2] - 2024-07-05

### Fixed

- Switched to using `ShouldSkipUpgrade` from `clustertest`

## [1.57.1] - 2024-07-05

### Fixed

- Allow upgrade tests to be run from Releases test pipeline

## [1.57.0] - 2024-07-05

### Changed

- Switched to using DNS resolver and HTTP client from `clustertest`

## [1.56.0] - 2024-07-02

### Changed

- Updated upgrade tests so they can test upgrades to Releases

## [1.55.0] - 2024-06-28

### Changed

- Made use of `GetWarningEventsForResource` from `clustertest` for Cert-Manager tests

### Added

- Use `failurehandler.AppIssues` to provide extra debugging when App-related tests fail (timeout)

## [1.54.1] - 2024-06-27

## [1.54.0] - 2024-06-27

### Changed

- Update `clustertest` to v1.7.0 to support the new environment variable for controlling what Release to use when creating clusters

## [1.53.0] - 2024-06-25

### Added

- Added a test case to check the status of all Jobs in the WC

### Changed

- Use actual types from Cert-Manager instead of using `unstructured` for `Certificate` and `ClusterIssuer`
- Refactored some functions to explicitly take in a context instance instead of using `context.Background()` so that timeouts set on the context can be respected

## [1.52.0] - 2024-06-25

### Changed

- Updated all dependencies to latest version

## [1.51.0] - 2024-06-24

### Changed

- Updated all depenedncies to latest version

## [1.50.0] - 2024-06-24

### Added

- Added a test case to ensure the hello-world ingress has a ready Certificate
- Included extra logging in ClusterIssuer test case to output the status and failing events of the post-install Helm Job.

## [1.49.0] - 2024-06-21

### Changed

- Updated `clustertest` to latest with additional logging for node checks
- Updated `cluster-standup-teardown` to latest with cluster-autoscaler config for `scaleDownUnneededTime`

## [1.48.0] - 2024-06-20

### Fixed

- Ensure timeout is always reset on the context in the AfterSuite to ensure enough time is given for cleanup

### Added

- Test if default apps are deployed before upgrading the cluster.
- Test workload cluster's Deployments, DaemonSets, StatefulSets and Pods before upgrading the cluster.
- Test if cluster is ready before upgrading the cluster (check Cluster resource Ready condition).
- Test if machine pools are ready and running before upgrading the cluster.
- Test if machine pools are ready and running in common tests.

### Changed

- Update clustertest to v1.3.0 to support releases with cluster Apps for Azure.
- Updated teleport api module to latest available.
- Increase node pool min size from 2 to 3 for CAPA upgrade test.
- Disable spot instances for CAPA upgrade suite, as we suspect that using spot instances is causing Upgrade suite failures lately.

### Removed

- Remove node checks from CAPA upgrade suite because we already check nodes in common tests after the upgrade.

### Added

- Additional logging added to the deployment scale test to display conditions of the pods and taints of the worker nodes

## [1.47.0] - 2024-06-14

### Added

- Add `china` test suite for `capa` provider.
- Add wildcard ingress DNS check test to the `hello` test.

## [1.46.0] - 2024-06-13

### Changed

- Update `clustertest` and `cluster-standup-teardown` to latest releases
- Switch to using new `ApplyBuiltCluster` in upgrade tests to avoid building the cluster twice

## [1.45.0] - 2024-06-10

### Changed

- Update `clustertest` to v1.0.0 to support Releases with cluster Apps
- Update `cluster-standup-teardown` to v1.5.0 to support Releases with cluster Apps

## [1.44.3] - 2024-06-10

### Changed

- Update `cluster-standup-teardown` to v1.5.0

## [1.44.2] - 2024-06-06

### Changed

- Update `cluster-standup-teardown` to v1.4.0

## [1.44.1] - 2024-05-17

### Changed

- Update `cluster-standup-teardown` to v1.3.0

## [1.44.0] - 2024-05-16

### Added

- Add test for CAPA cluster in Cilium ENI mode

## [1.43.0] - 2024-05-16

### Added

- Wait and test for `security-bundle` apps to be deployed.

### Changed

- Increase `kubeadmControlPlane` rollout timeout from 20min to 30min.
- Increase node roll check time to 180 seconds from 25 seconds in the upgrade test.
- Reduce the timeout for default apps checks

### Fixed

- Skip checking default-apps-aws version when unified cluster-aws app is deployed.

## [1.42.0] - 2024-05-14

### Added

- Add support for unified cluster-aws app. With cluster-aws v0.76.0 and newer, default apps are deployed with cluster-aws and default-apps-aws app is not deployed anymore.

## [1.41.0] - 2024-05-13

### Added

- CAPV on CAPZ tests.

### Changed

- Get base domain from Cluster values instead of default-apps values

## [1.40.0] - 2024-05-10

### Changed

- Make error messages actionable for Prometheus metrics query test failures
- Disabled `capa-private` until we have fixed the userdata issue with MachinePools on `goat`

## [1.39.1] - 2024-04-29

### Changed

- Updated cluster-standup-teardown to v1.0.2
- Made use of new `clusterbuilder.KubeContext()` function
- Updated readme requirements

### Removed

- Removed KubeContext const from each test suite

## [1.39.0] - 2024-04-26

### Changed

- Switched to using `cluster-standup-teardown` to handle cluster creation and deletion logic
- Removed cluster and default-apps values in favour of defaults from `cluster-standup-teardown`

## [1.38.0] - 2024-04-25

### Changed

- CAPZ: Change Helm values structure where root-level properties are moved to `.Values.global`.

## [1.37.0] - 2024-04-19

### Added

- Add common basic test that checks if Cluster Ready condition has Status=True.
- Add upgrade test that checks if control plane rolling update has finished (if it has started).

## [1.36.0] - 2024-04-18

### Changed

- Revert #169 by increasing CAPVCD CP nodes back to 3.
- Use default values of `cluster-cloud-director chart:v0.50.0`.
- Update README example kubeconfig for CAPVCD to use `gerbil` as `guppy` is dead.

## [1.35.0] - 2024-04-08

### Added

- Add support for mimir in the `metrics` test.

## [1.34.0] - 2024-04-04

### Added

- Include the MCs api endpoint when logging out the "checking connection to MC" message

### Changed

- Switch CAPVCD to Flatcar (1.25.16).

## [1.33.0] - 2024-03-28

### Changed

- Increase cluster creation timeout to 30 minutes.
- Switch CAPVCD values to 1.25.13.

## [1.32.0] - 2024-03-20

### Changed

- Increase cert-manager test timeout to 2 minutes.
- Enabled EKS tests.
- Avoid checking control plane metrics in EKS.

## [1.31.0] - 2024-03-14

### Changed

- Disabled EKS tests due to environment being broken

## [1.30.1] - 2024-03-14

### Fixed

- Set app versions when using `standup` CLI
- Create the `results.json` file as soon as possible when running `standup` in case the cluster creation fails to allows the `teardown` command to still use it.

## [1.30.0] - 2024-03-12

### Added

- Add a new test that checks if key workload cluster metrics exist in prometheus.

## [1.29.0] - 2024-02-29

### Added

- Add teleport connectivity test

## [1.28.0] - 2024-02-29

### Changed

- Bump Go version `v1.21` for teleport connectivity test
- Update CAPV values and make more use of chart's default values

### Added

- Try and use ingress nginx app's config if present.
- Enable ingress test for private CAPA test.

### Fixed

- In environments where an egress proxy exists, don't use 8.8.8.8 as a DNS resolver for the ingress test as that would prevent the proxy address from being resolved.

## [1.27.0] - 2024-02-14

### Changed

- Enable scale test for private CAPA clusters.
- Increase max node pool size to 5 for CAPA test suites.

## [1.26.2] - 2024-02-13

### Fixed

- Ensure upgrade tests install latest released version first

## [1.26.1] - 2024-02-12

### Changed

- Use `Standard_D4s_v5` and 2 replicas for workers in CAPZ.

## [1.26.0] - 2024-02-08

### Added

- Add tests on DeploymentSets, StatefulSets and DaemonSets to ensure all desired replicas/pods are running.

## [1.25.4] - 2024-02-08

### Changed

- Re-enable CAPVCD tests on gerbil.

## [1.25.3] - 2024-02-05

### Changed

- Disable Bastion Support for CAPZ

## [1.25.2] - 2024-01-31

### Changed

- Make PVC pod run unprivelleged.

## [1.25.1] - 2024-01-31

### Changed

- Add security context to PVC pod.

## [1.25.0] - 2024-01-30

### Changed

- Refactored `hello-world` tests to split out into individual (ordered) test cases to better understand where things fail
- Increased the timout of the `hello-world` ingress check from 10min to 15min
- Introduced a check for the ingress resources status being updated with the load balancer hostname

## [1.24.0] - 2024-01-26

### Changed

- Set min worker nodes to 2 for CAPA clusters
- Make the scale test dynamic based on the current number of worker nodes

## [1.23.2] - 2024-01-26

### Changed

- Use custom dialer when calling hello-world application to avoid DNS caching the not found result

## [1.23.1] - 2024-01-19

### Changed

- Disabled CAPVCD tests while we recover the broken MC

## [1.23.0] - 2024-01-19

### Added

- Add a retrying healthcheck call to the MC at the start of the test suite to ensure connection is usable

### Changed

- Re-enabled CAPA private test suite

## [1.22.0] - 2024-01-18

### Changed

- Disable capa private test suite until MC stability issues are solved

## [1.21.3] - 2024-01-17

### Changed

- Remove CPI config from CAPVCD tests so that we use the chart defaults instead.

## [1.21.2] - 2024-01-15

### Changed

- Consolidated test suite setup (`BeforeSuite` and `AfterSuite`) into a single, reusable module to reduce duplication.

### Fixed

- Added `AfterSuite` to perform test cluster cleanup. This should now cleanup clusters even if they timeout during creation in the `BeforeSuite`.

### Added

- Added EKS cluster support to the `standup` CLI

## [1.21.1] - 2024-01-11

### Fixed

- Fix ClusterIssuer test to actually keep checking for issues being ready until timeout
- Fixed typo in CAPA private suite name

## [1.21.0] - 2024-01-11

### Added

- CAPA private cluster tests
- EKS autoscale tests

### Changed

- Allow basic tests to be flakey and retry in case of network issues

## [1.20.4] - 2024-01-08

### Changed

- Reduce the number of CP nodes from 3 to 1 in CAPVCD tests in order to avoid timeouts.

## [1.20.3] - 2023-12-19

### Added

- Add test config for upgrades to be able to customize timeouts per provider.

## [1.20.2] - 2023-12-13

- Disable Bastion tests for `capa` provider.

## [1.20.1] - 2023-12-13

### Changed

- Update to new schema for `cluster-eks` values.

## [1.20.0] - 2023-12-11

### Changed

- Bump `clustertest` to v0.14.0 that increased the char count of cluster names to 20 chars
- CAPV: WCs have the default deny-all network policies

## [1.19.3] - 2023-12-05

### Fixed

- Increased timeout for observability-bundle apps.

## [1.19.2] - 2023-12-04

### Fixed

- Removed the old schema from the cluster-aws values

## [1.19.1] - 2023-12-04

### Fixed

- include both schema versions in CAPA cluster values file while migration is underway

## [1.19.0] - 2023-12-01

### Added

- Add initial support for new cluster app Helm values structure where root-level properties are moved to `.Values.global`.

## [1.18.0] - 2023-11-28

### Added

- Add `observability-bundle` test in the common/apps.go file.

## [1.17.1] - 2023-11-26

### Changed

- Re-enabled CAPVCD tests
- Small cleanup tasks - added some relevant comments, explicitly set false bools, added logging to scale test

## [1.17.0] - 2023-11-15

### Added

- Add new test provider EKS.
- Add test for autoscaling MachinePool nodes.

## [1.16.2] - 2023-11-13

### Changed

- Fix CAPV tests by switching to Flatcar image.

## [1.16.1] - 2023-11-03

### Changed

- Updated `clustertest` to v0.12.1` to fix upgrade tests.

## [1.16.0] - 2023-11-02

### Changed

- Updated `clustertest` to v0.12.0` that now creates a ServiceAccount in the workload cluster to use for authentication when communicating with the WC in tests and updates `GetExpectedControlPlaneReplicas` to handle managed clusters such as EKS (introduced in `v0.11.0`)

## [1.15.1] - 2023-11-02

## [1.15.0] - 2023-10-06

### Changed

- Vsphere now uses IPAM also for WC's Service LB (kubevip)
- Moved `helpers` into `internal` directory
- Moved `common` into `internal` directory
- Removed unused function
- Cleaned up Readme
- Updated `clustertest` to v0.10.0
- Change control plane node test to use new `GetExpectedControlPlaneReplicas` helper function

## [1.14.0] - 2023-10-05

### Changed

- Use Spot instances for CAPA tests.
- Use smaller volumes sizes for CAPA tests.
- Updated `clustertest` to v0.9.0.
- Make timeouts more relevant to the context of the test

## [1.13.0] - 2023-09-15

### Changed

- Updated `clustertest` to v0.7.0.
- Refactored app deployment to use `clustertest` helper functions.

## [1.12.1] - 2023-09-12

### Changed

- Refactored the various app status checks to make use of the helper functions in `clustertest`
- Updated `clustertest` to v0.4.0

## [1.12.0] - 2023-09-12

### Added

- Add test that deploys hello-world application.
- Add a cert-manager ClusterIssuer readiness test.

## [1.11.1] - 2023-08-31

### Changed

- Shrink container image by excluding build artifacts and language files.
- Rely on `cluster-aws` default values when installing the chart.

### Docs

- Updated readme info

### Changed

- Bumped `clustertest` to v0.3.1 with fix for `ClusterValues` unmarshalling if different `NodePool` types
- Refactored node tests to reuse code now the `NodePool` type fix is in `clustertest`

## [1.11.0] - 2023-08-29

### Added

- Generate test result reports

## [1.10.0] - 2023-08-29

### Changed

- Bumped clustertest to `v0.3.0` to be able to set the app `Organization`.
- Bumped clustertest to `v0.2.0` to use custom app values.
- Refactored default app tests so they can log out current state during iterations
- Log out the non-running pods in test spec to show progress
- Bump Ginkgo to v2.12.0

## [1.9.0] - 2023-08-21

### Added

- Add a PVC test.

### Fixed

- Bastion tests are disabled for CAPV.

### Changed

- Refactored state management to use singleton

## [1.8.0] - 2023-08-14

### Added

- Add common test to make sure all default apps are marked as `deployed`.
- Upgrade cluster tests

### Changed

- Bumped clustertest to `v0.1.1` to fix `GITHUB_TOKEN` issue.
- Bumped clustertest to `v0.2.0` to use custom app values.

### Added

- Upgrade cluster tests

## [1.7.0] - 2023-07-20

### Changed

- Abstract away the cluster app creation to a provider-specific function to handle provider specific requirements (such as VSphere credentials as extra config)
- Bump `clustertest` to v0.0.18

## [1.6.0] - 2023-07-20

### Added

- `standup` now supports specifying cluster app and default-apps app versions as arguments, defaulting to latest

## [1.5.0] - 2023-07-17

### Added

- CLI tool `standup` for creating test clusters outside of the test suite
- CLI tool `teardown` for deleting test clusters previously created

## [1.4.0] - 2023-07-14

### Added

- Support marking test suites as skipped / ignored by prefixing the directory with `X`
- Tests verifying control plane nodes and worker nodes are consistently Running
- Tests that verify cross-provider DNS records

### Changed

- Marked CAPV standard test suite as active (removed the static IP for control plane -> relying on IPAM).
- Marked CAPV standard test suite as skipped until it can reliably run the tests.
- Changed parameters for CAPVCD tests by applying latest schema changes.
- Changed parameters for CAPVCD tests for `0.12.0` release.

## [1.3.0] - 2023-05-30

## Added

- CAPV standard test suite

## [1.2.0] - 2023-05-12

### Changed

- Wait for Org to finish deleting when deleting cluster
- Increased Ginkgo suite timeout to 4 hour
- Continue running other remaining test suites when a suite fails

## [1.1.0] - 2023-04-19

### Docs

- Updated readme with instructions on adding tests

## Added

- Ability to run tests against an existing WC. To do this export E2E_WC_NAME and E2E_WC_NAMESPACE

## [1.0.2] - 2023-03-31

### Added

- Prebuild the test suites in the Docker image to speed up starting the tests

## [1.0.1] - 2023-03-31

### Changed

- Bumped custertest to v0.0.7

## [1.0.0] - 2023-03-30

### Added

- CAPA standard test suite
- CAPZ standard test suite
- CAPVCD standard test suite
- Example common tests
- Dockerfile for running tests in CI

[Unreleased]: https://github.com/giantswarm/cluster-test-suites/compare/v7.14.0...HEAD
[7.14.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.13.0...v7.14.0
[7.13.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.12.0...v7.13.0
[7.12.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.11.0...v7.12.0
[7.11.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.10.1...v7.11.0
[7.10.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.10.0...v7.10.1
[7.10.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.9.5...v7.10.0
[7.9.5]: https://github.com/giantswarm/cluster-test-suites/compare/v7.9.4...v7.9.5
[7.9.4]: https://github.com/giantswarm/cluster-test-suites/compare/v7.9.3...v7.9.4
[7.9.3]: https://github.com/giantswarm/cluster-test-suites/compare/v7.9.2...v7.9.3
[7.9.2]: https://github.com/giantswarm/cluster-test-suites/compare/v7.9.1...v7.9.2
[7.9.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.9.0...v7.9.1
[7.9.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.8.1...v7.9.0
[7.8.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.8.0...v7.8.1
[7.8.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.7.5...v7.8.0
[7.7.5]: https://github.com/giantswarm/cluster-test-suites/compare/v7.7.4...v7.7.5
[7.7.4]: https://github.com/giantswarm/cluster-test-suites/compare/v7.7.3...v7.7.4
[7.7.3]: https://github.com/giantswarm/cluster-test-suites/compare/v7.7.2...v7.7.3
[7.7.2]: https://github.com/giantswarm/cluster-test-suites/compare/v7.7.1...v7.7.2
[7.7.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.7.0...v7.7.1
[7.7.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.6.2...v7.7.0
[7.6.2]: https://github.com/giantswarm/cluster-test-suites/compare/v7.6.1...v7.6.2
[7.6.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.6.0...v7.6.1
[7.6.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.5.4...v7.6.0
[7.5.4]: https://github.com/giantswarm/cluster-test-suites/compare/v7.5.3...v7.5.4
[7.5.3]: https://github.com/giantswarm/cluster-test-suites/compare/v7.5.2...v7.5.3
[7.5.2]: https://github.com/giantswarm/cluster-test-suites/compare/v7.5.1...v7.5.2
[7.5.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.5.0...v7.5.1
[7.5.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.4.0...v7.5.0
[7.4.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.3.0...v7.4.0
[7.3.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.2.2...v7.3.0
[7.2.2]: https://github.com/giantswarm/cluster-test-suites/compare/v7.2.1...v7.2.2
[7.2.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.2.0...v7.2.1
[7.2.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.1.0...v7.2.0
[7.1.0]: https://github.com/giantswarm/cluster-test-suites/compare/v7.0.1...v7.1.0
[7.0.1]: https://github.com/giantswarm/cluster-test-suites/compare/v7.0.0...v7.0.1
[7.0.0]: https://github.com/giantswarm/cluster-test-suites/compare/v6.4.0...v7.0.0
[6.4.0]: https://github.com/giantswarm/cluster-test-suites/compare/v6.3.0...v6.4.0
[6.3.0]: https://github.com/giantswarm/cluster-test-suites/compare/v6.2.0...v6.3.0
[6.2.0]: https://github.com/giantswarm/cluster-test-suites/compare/v6.1.0...v6.2.0
[6.1.0]: https://github.com/giantswarm/cluster-test-suites/compare/v6.0.0...v6.1.0
[6.0.0]: https://github.com/giantswarm/cluster-test-suites/compare/v5.0.0...v6.0.0
[5.0.0]: https://github.com/giantswarm/cluster-test-suites/compare/v4.1.0...v5.0.0
[4.1.0]: https://github.com/giantswarm/cluster-test-suites/compare/v4.0.3...v4.1.0
[4.0.3]: https://github.com/giantswarm/cluster-test-suites/compare/v4.0.2...v4.0.3
[4.0.2]: https://github.com/giantswarm/cluster-test-suites/compare/v4.0.1...v4.0.2
[4.0.1]: https://github.com/giantswarm/cluster-test-suites/compare/v4.0.0...v4.0.1
[4.0.0]: https://github.com/giantswarm/cluster-test-suites/compare/v3.1.0...v4.0.0
[3.1.0]: https://github.com/giantswarm/cluster-test-suites/compare/v3.0.0...v3.1.0
[3.0.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.7.1...v3.0.0
[2.7.1]: https://github.com/giantswarm/cluster-test-suites/compare/v2.7.0...v2.7.1
[2.7.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.6.3...v2.7.0
[2.6.3]: https://github.com/giantswarm/cluster-test-suites/compare/v2.6.2...v2.6.3
[2.6.2]: https://github.com/giantswarm/cluster-test-suites/compare/v2.6.1...v2.6.2
[2.6.1]: https://github.com/giantswarm/cluster-test-suites/compare/v2.6.0...v2.6.1
[2.6.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.5.0...v2.6.0
[2.5.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.4.2...v2.5.0
[2.4.2]: https://github.com/giantswarm/cluster-test-suites/compare/v2.4.1...v2.4.2
[2.4.1]: https://github.com/giantswarm/cluster-test-suites/compare/v2.4.0...v2.4.1
[2.4.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.3.0...v2.4.0
[2.3.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.2.0...v2.3.0
[2.2.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.1.1...v2.2.0
[2.1.1]: https://github.com/giantswarm/cluster-test-suites/compare/v2.1.0...v2.1.1
[2.1.0]: https://github.com/giantswarm/cluster-test-suites/compare/v2.0.2...v2.1.0
[2.0.2]: https://github.com/giantswarm/cluster-test-suites/compare/v2.0.1...v2.0.2
[2.0.1]: https://github.com/giantswarm/cluster-test-suites/compare/v2.0.0...v2.0.1
[2.0.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.99.0...v2.0.0
[1.99.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.98.0...v1.99.0
[1.98.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.97.1...v1.98.0
[1.97.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.97.0...v1.97.1
[1.97.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.96.1...v1.97.0
[1.96.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.96.0...v1.96.1
[1.96.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.6...v1.96.0
[1.95.6]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.5...v1.95.6
[1.95.5]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.4...v1.95.5
[1.95.4]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.3...v1.95.4
[1.95.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.2...v1.95.3
[1.95.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.1...v1.95.2
[1.95.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.95.0...v1.95.1
[1.95.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.94.0...v1.95.0
[1.94.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.93.0...v1.94.0
[1.93.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.92.1...v1.93.0
[1.92.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.92.0...v1.92.1
[1.92.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.91.0...v1.92.0
[1.91.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.90.0...v1.91.0
[1.90.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.89.0...v1.90.0
[1.89.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.88.0...v1.89.0
[1.88.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.87.2...v1.88.0
[1.87.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.87.1...v1.87.2
[1.87.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.87.0...v1.87.1
[1.87.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.86.0...v1.87.0
[1.86.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.85.0...v1.86.0
[1.85.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.84.0...v1.85.0
[1.84.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.83.1...v1.84.0
[1.83.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.83.0...v1.83.1
[1.83.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.82.0...v1.83.0
[1.82.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.81.0...v1.82.0
[1.81.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.80.0...v1.81.0
[1.80.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.79.0...v1.80.0
[1.79.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.78.0...v1.79.0
[1.78.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.77.0...v1.78.0
[1.77.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.76.4...v1.77.0
[1.76.4]: https://github.com/giantswarm/cluster-test-suites/compare/v1.76.3...v1.76.4
[1.76.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.76.2...v1.76.3
[1.76.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.76.1...v1.76.2
[1.76.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.76.0...v1.76.1
[1.76.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.75.1...v1.76.0
[1.75.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.75.0...v1.75.1
[1.75.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.74.0...v1.75.0
[1.74.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.73.0...v1.74.0
[1.73.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.72.0...v1.73.0
[1.72.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.71.2...v1.72.0
[1.71.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.71.1...v1.71.2
[1.71.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.71.0...v1.71.1
[1.71.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.70.1...v1.71.0
[1.70.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.70.0...v1.70.1
[1.70.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.69.0...v1.70.0
[1.69.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.68.0...v1.69.0
[1.68.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.67.0...v1.68.0
[1.67.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.66.1...v1.67.0
[1.66.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.66.0...v1.66.1
[1.66.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.65.0...v1.66.0
[1.65.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.64.0...v1.65.0
[1.64.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.63.1...v1.64.0
[1.63.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.63.0...v1.63.1
[1.63.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.62.1...v1.63.0
[1.62.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.62.0...v1.62.1
[1.62.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.61.1...v1.62.0
[1.61.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.61.0...v1.61.1
[1.61.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.60.0...v1.61.0
[1.60.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.59.0...v1.60.0
[1.59.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.58.0...v1.59.0
[1.58.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.57.2...v1.58.0
[1.57.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.57.1...v1.57.2
[1.57.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.57.0...v1.57.1
[1.57.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.56.0...v1.57.0
[1.56.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.55.0...v1.56.0
[1.55.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.54.1...v1.55.0
[1.54.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.54.0...v1.54.1
[1.54.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.53.0...v1.54.0
[1.53.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.52.0...v1.53.0
[1.52.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.51.0...v1.52.0
[1.51.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.50.0...v1.51.0
[1.50.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.49.0...v1.50.0
[1.49.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.48.0...v1.49.0
[1.48.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.47.0...v1.48.0
[1.47.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.46.0...v1.47.0
[1.46.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.45.0...v1.46.0
[1.45.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.44.3...v1.45.0
[1.44.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.44.2...v1.44.3
[1.44.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.44.1...v1.44.2
[1.44.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.44.0...v1.44.1
[1.44.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.43.0...v1.44.0
[1.43.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.42.0...v1.43.0
[1.42.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.41.0...v1.42.0
[1.41.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.40.0...v1.41.0
[1.40.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.39.1...v1.40.0
[1.39.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.39.0...v1.39.1
[1.39.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.38.0...v1.39.0
[1.38.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.37.0...v1.38.0
[1.37.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.36.0...v1.37.0
[1.36.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.35.0...v1.36.0
[1.35.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.34.0...v1.35.0
[1.34.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.33.0...v1.34.0
[1.33.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.32.0...v1.33.0
[1.32.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.31.0...v1.32.0
[1.31.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.30.1...v1.31.0
[1.30.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.30.0...v1.30.1
[1.30.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.29.0...v1.30.0
[1.29.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.28.0...v1.29.0
[1.28.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.27.0...v1.28.0
[1.27.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.26.2...v1.27.0
[1.26.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.26.1...v1.26.2
[1.26.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.26.0...v1.26.1
[1.26.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.25.4...v1.26.0
[1.25.4]: https://github.com/giantswarm/cluster-test-suites/compare/v1.25.3...v1.25.4
[1.25.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.25.2...v1.25.3
[1.25.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.25.1...v1.25.2
[1.25.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.25.0...v1.25.1
[1.25.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.24.0...v1.25.0
[1.24.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.23.2...v1.24.0
[1.23.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.23.1...v1.23.2
[1.23.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.23.0...v1.23.1
[1.23.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.22.0...v1.23.0
[1.22.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.21.3...v1.22.0
[1.21.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.21.2...v1.21.3
[1.21.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.21.1...v1.21.2
[1.21.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.21.0...v1.21.1
[1.21.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.20.4...v1.21.0
[1.20.4]: https://github.com/giantswarm/cluster-test-suites/compare/v1.20.3...v1.20.4
[1.20.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.20.2...v1.20.3
[1.20.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.20.1...v1.20.2
[1.20.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.20.0...v1.20.1
[1.20.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.19.3...v1.20.0
[1.19.3]: https://github.com/giantswarm/cluster-test-suites/compare/v1.19.2...v1.19.3
[1.19.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.19.1...v1.19.2
[1.19.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.19.0...v1.19.1
[1.19.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.18.0...v1.19.0
[1.18.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.17.1...v1.18.0
[1.17.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.17.0...v1.17.1
[1.17.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.16.2...v1.17.0
[1.16.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.16.1...v1.16.2
[1.16.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.16.0...v1.16.1
[1.16.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.15.1...v1.16.0
[1.15.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.15.0...v1.15.1
[1.15.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.14.0...v1.15.0
[1.14.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.13.0...v1.14.0
[1.13.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.12.1...v1.13.0
[1.12.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.12.0...v1.12.1
[1.12.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.11.1...v1.12.0
[1.11.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.11.0...v1.11.1
[1.11.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.10.0...v1.11.0
[1.10.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.9.0...v1.10.0
[1.9.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.8.0...v1.9.0
[1.8.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.7.0...v1.8.0
[1.7.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.6.0...v1.7.0
[1.6.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.5.0...v1.6.0
[1.5.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.4.0...v1.5.0
[1.4.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.3.0...v1.4.0
[1.3.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/giantswarm/cluster-test-suites/compare/v1.0.2...v1.1.0
[1.0.2]: https://github.com/giantswarm/cluster-test-suites/compare/v1.0.1...v1.0.2
[1.0.1]: https://github.com/giantswarm/cluster-test-suites/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/giantswarm/cluster-test-suites/releases/tag/v1.0.0
