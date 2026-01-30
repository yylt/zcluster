# EOS ControlPlane + Infra Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Deliver a fresh Go module that provides EOS-based infrastructure and controlplane controllers (job orchestration + MachineDeployment→EOSMachineDeployment translation) adhering to the PRD.

**Architecture:** Build on controller-runtime manager with two reconcilers: `infra.EOSClusterReconciler` handles EOS API parity with prior OpenStack logic, while `controlplan.ControlPlaneReconciler` coordinates Kubernetes Job CRDs and mutates `MachineDeployment` specs into the EOS-specific schema before handing off to infra. Custom resource types under `apis/eos/v1alpha1` capture desired state and include conversion helpers.

**Tech Stack:** Go 1.21, controller-runtime v0.17, Kubernetes API machinery, eosclient shim (wrapping OpenStack-like calls), standard `go test` and `golint`.

### Task 1: Initialize Module + Manager Skeleton
**Files:**
- Create: `go.mod`
- Create: `main.go`
- Create: `cmd/manager/main.go`
- Create: `internal/version/version.go`
- Create: `pkg/runtime/scheme/scheme.go`
- Test: `go test ./...`

**Step 1: Initialize module**
```bash
cd /home/pi/gopath/src/github.com/yylt/zcluster
GO111MODULE=on go mod init github.com/yylt/zcluster
```
Expected: `go: creating new go.mod`.

**Step 2: Add core dependencies**
```bash
go get sigs.k8s.io/controller-runtime@v0.17.3 k8s.io/apimachinery@v0.29.0 k8s.io/api@v0.29.0
go mod tidy
```
Expected: dependency graph resolves without errors.

**Step 3: Author `main.go` shim**
```go
package main

import "github.com/yylt/zcluster/cmd/manager"

func main() { manager.Execute() }
```

**Step 4: Implement `cmd/manager/main.go`**
- Parse flags for metrics/leader election + config file.
- Build controller-runtime manager loading shared scheme via `pkg/runtime/scheme`.
- Register controllers (placeholders) and start manager.

**Step 5: Add version helper**
- `internal/version/version.go` exposes git SHA + semantic version with placeholders for future ldflags.

**Step 6: Define scheme helper**
- `pkg/runtime/scheme/scheme.go` registers Kubernetes core types plus custom EOS APIs (to be added later).

**Step 7: Verify format & build**
```bash
go fmt ./...
go build ./...
```
Expected: zero build errors.

### Task 2: Model EOS CRDs and Deep-Copy
**Files:**
- Create: `apis/eos/v1alpha1/types.go`
- Create: `apis/eos/v1alpha1/zz_generated.deepcopy.go`
- Create: `apis/controlplane/v1alpha1/types.go`
- Test: `go test ./apis/...`

**Step 1: Define EOS infra types**
- `EOSCluster`, `EOSClusterSpec`, `EOSClusterStatus` (network IDs, image refs, conditions mirroring OpenStack).
- `EOSMachineTemplate`, `EOSMachineDeployment`, `EOSMachineSpec` (flavor, AZ, cloud config secret refs).
- Add `+kubebuilder:object:root=true` markers for CRD generation compatibility.

**Step 2: Define controlplane types**
- `ControlPlaneJob`, `ControlPlaneJobSpec` describing playbook image, execution mode, target selectors, status conditions.
- Include annotations for job TTL + concurrency policy.

**Step 3: Author manual deepcopy stubs**
- Since controller-gen unavailable, write `zz_generated.deepcopy.go` manually to satisfy runtime.Object interface (copy slices, maps, status conditions).

**Step 4: Wire CRDs into scheme**
- Update `pkg/runtime/scheme/scheme.go` to call `controlplanev1alpha1.AddToScheme` and `eosv1alpha1.AddToScheme`.

**Step 5: Unit tests**
```go
func TestEOSMachineDeepCopy(t *testing.T) { ... }
```
- Ensure copies don't share backing arrays by mutating after copy.

**Step 6: Run tests**
```bash
go test ./apis/...
```
Expected: PASS.

### Task 3: Implement EOS Infra Client + Controller
**Files:**
- Create: `pkg/eos/client/client.go`
- Create: `pkg/eos/client/mock.go`
- Create: `pkg/controllers/infra/reconciler.go`
- Create: `pkg/controllers/infra/reconciler_test.go`

**Step 1: Client abstraction**
- Interface with methods: `EnsureNetwork`, `EnsureMachine`, `DeleteMachine`, `GetMachineStatus`.
- Provide struct wrapping EOS REST endpoints (reuse OpenStack semantics) reading auth from env/secret; methods stubbed with TODO but returning deterministic data for tests.

**Step 2: Controller struct**
- `type EOSClusterReconciler struct { client.Client; scheme *runtime.Scheme; eos eosclient.Interface }`.
- Watch `EOSCluster` + `EOSMachineDeployment` resources.
- Reconcile flow: fetch cluster, ensure API credentials, iterate desired machine sets -> call eos client to ensure machines -> update status conditions mirroring OpenStack logic from PRD (InfrastructureReady, NodePoolsReady).

**Step 3: Status updates**
- Set `status.ReadyReplicas`, `status.Conditions` with helper `SetCondition`.

**Step 4: Unit tests**
- Use fake client + mock EOS to assert ensure methods invoked, status patched.
- Table tests covering: new cluster creation, replica drift, delete finalizer.

**Step 5: Register controller**
- Update `cmd/manager/main.go` to set up controller with manager, watch `EOSCluster`, `EOSMachineDeployment`, `MachineDeployment` (for label selectors).

**Step 6: Verify**
```bash
go test ./pkg/controllers/infra -run TestEOSClusterReconciler
```
Expected: PASS.

### Task 4: ControlPlane Job Controller + Converter
**Files:**
- Create: `pkg/controllers/controlplan/reconciler.go`
- Create: `pkg/controllers/controlplan/converter.go`
- Create: `pkg/controllers/controlplan/reconciler_test.go`
- Create: `pkg/controllers/controlplan/converter_test.go`

**Step 1: Job controller**
- Watch `ControlPlaneJob` and related `Cluster`/`MachineDeployment` CRs.
- When `Cluster` status reaches `Provisioned`, create/update Kubernetes `batchv1.Job` spec using playbook image, configmap + secret references from annotations described in PRD.
- Track executions in `ControlPlaneJobStatus` (phase, jobRef, conditions) and avoid duplicate Jobs by checking active Jobs in namespace.

**Step 2: MachineDeployment converter**
- Provide helper `func ConvertMachineDeployment(md *clusterv1.MachineDeployment) *eosv1alpha1.EOSMachineDeployment` mapping replicas, template metadata, infraclasses into EOS spec (flavor, image from annotations `eos.zcluster.io/*`).
- Set defaults for AZ, networks from cluster spec.

**Step 3: Integrate**
- In reconciler, whenever `MachineDeployment` event arrives, call converter and `CreateOrUpdate` corresponding `EOSMachineDeployment` to hand off to infra controller.

**Step 4: Tests**
- Fake client verifying Job creation with expected volume mounts + TTL.
- Converter tests ensuring metadata propagation and deterministic names.

**Step 5: Register controller**
- `cmd/manager/main.go` adds `controlplan.SetupWithManager(mgr, eosclient)` to ensure watchers on `Cluster`, `MachineDeployment`, `ControlPlaneJob`.

**Step 6: Docs**
- Update `README` (create if needed) summarizing CRDs and controllers for future devs.

### Task 5: Configuration, RBAC, and Samples
**Files:**
- Create: `config/rbac/role.yaml`
- Create: `config/samples/eos_cluster.yaml`
- Create: `config/samples/controlplane_job.yaml`
- Modify: `README.md`

**Step 1: Minimal RBAC**
- Role allowing get/list/watch/update on `eosclusters`, `eosmachinedeployments`, `controlplanejobs`, `batch/jobs`, `secrets`, `configmaps`.

**Step 2: Sample manifests**
- Provide example `EOSCluster` + `MachineDeployment` + annotation usage drawn from PRD for verifying flows manually.

**Step 3: README**
- Document build, CRDs, controllers, verification commands (`go build`, `golint`, `kubectl apply -f config/samples`).

### Task 6: Verification + Tooling Scripts
**Files:**
- Create: `Makefile`
- Modify: `go.mod` (add golang.org/x/lint)
- Create: `hack/test.sh`

**Step 1: Install lint dependency**
```bash
go install golang.org/x/lint/golint@latest
```
- Add directive in README to install.

**Step 2: Makefile targets**
- `make lint`: `golint ./...`
- `make test`: `go test ./...`
- `make build`: `go build ./...`
- `make verify`: runs lint+test+build sequentially (used per user instruction).

**Step 3: Hack script**
- `hack/test.sh` to wrap `set -euo pipefail; go test ./...` for CI.

**Step 4: Final verification**
```bash
make verify
```
Expected: Clean lint/build/test run.
