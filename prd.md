## 1. 需求背景
- 企业内部 PaaS 托管在 EOS（宿主机 Kubernetes 集群内运行的 OpenStack 容器）上，当前缺乏一体化的 “虚拟机 + Kubernetes 集群” 自助服务流程，环境申请依赖运维手工，无法快速响应业务。
- 多租户应用部署要求强隔离及弹性容量，需要对 10 个租户提供最多 10,000 台虚拟机、500 个 Kubernetes 集群的按需交付、扩缩、销毁能力。
- 目标是在现有 EOS 基础上引入 cluster-api provider-openstack（CAPI）或 Terraform 进行虚拟机生命周期管理，并通过标准化 Ansible Playbook 在虚拟机内部部署 Kubernetes 集群，整体遵循无状态、云原生方式，易于纳入 GitOps 流程。

## 2. 使用场景
- **开发/测试环境自助**：项目团队从 PaaS 门户申请隔离集群，自动生成控制/工作节点 VM 并部署 Kubernetes，测试完成后一键释放。
- **多租户 PaaS 运行环境**：每个租户可自助创建多个生产级集群，平台负责配额控制、审计和生命周期管理。
- **性能压测与专项项目**：在短时间内批量创建集群用于性能压测或专项 PoC，完成后快速销毁释放资源。
- **中间件验证/培训实验室**：通过集群模板快速拉起标准化集群，以便中间件团队或培训活动重复使用。

## 3. 社区分析
### 3.1 cluster-api vs Terraform

| 维度 | cluster-api.sigs.k8s.io | Terraform |
| --- | --- | --- |
| 资源抽象 | 聚焦 Kubernetes 集群生命周期，可描述 ControlPlane、MachineDeployment | 通用 IaC，可管理任意云资源、网络和存储 |
| 状态模型 | 控制器持续调和，天然云原生、支持 GitOps | 基于计划与应用，执行完毕后无内建调和，需要外部控制 loop |
| 生态集成 | 与 k8s API、CRD、CAPI Provider 深度绑定，适合 k8s-centric 平台 | 大量 provider（含 OpenStack），操作成熟，网络/安全组能力强 |
| 可扩展性 | 通过 Provider 和 Bootstrap 组件扩展，专注集群构建 | 通过模块复用，广泛应用于多云与基础设施编排 |
| 上手复杂度 | 需掌握 CAPI 资源模型与 controller 运行；适合已有 k8s 控制平面 | HCL 模板直观，团队普遍熟悉 |
| 方案选择 | 针对本项目，需要在现有 k8s 自助平台内原生管理集群生命周期，优先选用 cluster-api provider-openstack 以减少工具链切换，确保调和能力 | 作为补充，可在网络、存储、LB 等复杂资源场景中调用 Terraform 模块，与 CAPI 协同 |


**技术选型**：采用 cluster-api.sigs.k8s.io 作为虚拟机生命周期管理的核心方案。

**选型理由**：
| 维度 | cluster-api.sigs.k8s.io 优势 |
| --- | --- |
| 定位 | Kubernetes 原生集群生命周期编排，控制器持续调和，天然适配 K8s 生态 |
| 状态模型 | 声明式 API + 控制器调和循环，自动维持期望状态，无需额外状态管理 |
| OpenStack 支撑 | provider-openstack 直接映射 Nova/Neutron API，贴近集群语义，成熟稳定 |
| 扩展性 | 通过 CRD 和 Controller 扩展，可自定义 bootstrap provider 和 infrastructure provider |
| 事件驱动 | 基于 Kubernetes Informer 机制，实时响应资源变化，触发自动化流程 |
| 多租户隔离 | 利用 Kubernetes Namespace 实现租户隔离，权限控制基于 RBAC |
| 可观测性 | 所有状态存储在 etcd，易于监控、审计和故障排查 |
| 社区生态 | CNCF 项目，社区活跃，与 Kubernetes 版本同步演进 |

**架构优势**：
1. **统一控制面**：管理集群和目标集群使用相同的 Kubernetes API，降低学习成本
2. **声明式管理**：通过 CR 描述期望状态，控制器自动调和，支持 GitOps 工作流
3. **事件驱动自动化**：VM 状态变化自动触发 Ansible Playbook 执行，无需轮询
4. **弹性扩展**：控制器可水平扩展，支持大规模集群管理（500+ 集群）
5. **故障自愈**：控制器持续调和，自动修复配置漂移和故障节点

### 3.2 VM 创建 + Ansible Playbook 镜像执行的云原生组合
1. **虚拟机创建**：
   - CAPI：通过 Cluster、OpenStackCluster、KubeControlPlane（自定义 bootstrap）、MachineDeployment CRD 描述 VM 集合，控制器调用 OpenStack API 创建/伸缩。

2. **Kubernetes 安装（基于 Playbook 镜像）**：
   - **执行环境**：ansible-playbook 在管理集群的 Pod 容器内执行，通过 Kubernetes Job 方式运行。
   - **Playbook 镜像**：每个集群可指定不同的 Playbook 镜像（如 `registry.example.com/k8s-playbook:v1.28.0`），镜像内包含完整的 Ansible Playbook、roles、模块和依赖。
   - **配置存储**：Ansible 配置（inventory、变量、SSH 密钥等）存储在 ConfigMap 和 Secret 中，与目标集群 CR 关联。
   - **变更监听**：通过 Kubernetes Controller 监听 Cluster CR 和 MachineDeployment CR 的状态变化，自动触发对应的 Ansible Job。
   - **执行流程**：Job Pod 使用指定的 Playbook 镜像启动，从 ConfigMap 加载 inventory 和变量，通过 Secret 中的 SSH 密钥连接目标 VM，执行无状态安装流程。

3. **Playbook 镜像管理**：
   - **镜像版本化**：不同 Kubernetes 版本对应不同 Playbook 镜像（如 `k8s-playbook:v1.28.0`、`k8s-playbook:v1.29.0`）。
   - **自定义镜像**：租户可提供自定义 Playbook 镜像，实现特殊配置需求（如特定 CNI、安全加固、企业标准）。
   - **镜像内容**：镜像包含 Ansible、Playbook 文件、roles、Python 依赖、kubectl/kubeadm 等工具。

4. **触发机制**：
   - **自动触发**：
     - 新集群创建：Cluster CR `Status.Phase` 从 `Provisioning` 变为 `Provisioned` 时触发安装 Job
     - 节点扩容：MachineDeployment CR `Status.ReadyReplicas` 增加时触发节点加入 Job
     - 节点缩容：MachineDeployment CR `Status.ReadyReplicas` 减少时触发节点清理 Job
     - 集群升级：Cluster CR `Spec.Version` 变化时触发升级 Job
   - **手动触发**：
     - 通过创建 AnsiblePlaybookRun CR 手动触发 Playbook 执行，用于调试、修复、配置变更等场景
     - 支持指定目标集群、Playbook 镜像、执行参数、目标节点等

5. **执行策略**：
   - **串行执行**：默认策略，同一集群的 Playbook Job 串行执行，避免并发冲突
     - 优势：安全可靠，避免配置冲突，易于排查问题
     - 劣势：扩容大量节点时耗时较长
   - **并行执行**：可选策略，多个节点的 Playbook 并行执行
     - 优势：扩容速度快，适合大规模节点操作
     - 劣势：需要 Playbook 支持幂等性和并发安全，故障排查复杂
   - **混合策略**：控制面节点串行，工作节点并行，平衡安全性和效率

6. **云原生特性**：所有配置、变量、证书策略都存储在 Kubernetes 资源中，触发流程由 Controller 事件驱动；Ansible Runner 以 Kubernetes Job 方式运行，支持弹性扩缩与重试，无服务器本地状态。

## 4. 模块流程
### 4.1 数据流图
```mermaid
flowchart TB
    subgraph Portal["租户/Portal"]
        User[用户请求]
    end

    subgraph API["PaaS API"]
        APIServer[API Server]
    end

    subgraph Orchestration["集群编排服务"]
        Controller[集群控制器]
        Validator[配额校验器]
    end

    subgraph ManagementCluster["管理集群 Kubernetes"]
        subgraph CAPI["Cluster API"]
            ClusterCR[Cluster CR]
            OSClusterCR[OpenStackCluster CR]
            MachineDeployment[MachineDeployment CR]
            KubeadmCP[KubeadmControlPlane CR]
        end

        subgraph Config["配置存储"]
            AnsibleCM[AnsibleConfig ConfigMap]
            InventoryCM[Inventory ConfigMap]
            SSHSecret[SSH Secret]
        end

        subgraph AnsibleController["Ansible Controller"]
            Watcher[CR 变更监听器]
            JobCreator[Job 创建器]
        end

        subgraph AnsibleExec["Ansible 执行层"]
            AnsibleJob[Ansible Job Pod]
        end
    end

    subgraph OpenStack["OpenStack EOS"]
        NovaAPI[Nova API]
        NeutronAPI[Neutron API]
    end

    subgraph VMs["虚拟机集群"]
        ControlPlaneVM[控制面 VM]
        WorkerVM[工作节点 VM]
    end

    subgraph K8sCluster["目标 Kubernetes 集群"]
        APIServer[API Server]
        Kubelet[Kubelet]
        CNI[CNI 插件]
    end

    User -->|"POST /clusters<br/>{name, nodes, version}"| APIServer
    APIServer -->|"ClusterSpec JSON"| Controller
    Controller -->|"校验配额"| Validator
    Controller -->|"创建 Cluster CR<br/>apiVersion: cluster.x-k8s.io/v1beta1"| ClusterCR
    Controller -->|"创建 OpenStackCluster CR<br/>spec: {cloudName, network}"| OSClusterCR
    Controller -->|"创建 MachineDeployment CR<br/>spec: {replicas, template}"| MachineDeployment
    Controller -->|"创建 ConfigMap<br/>data: {inventory.ini, vars.yml}"| AnsibleCM
    Controller -->|"创建 Secret<br/>data: {ssh-privatekey}"| SSHSecret

    ClusterCR -->|"调和循环"| NovaAPI
    OSClusterCR -->|"网络配置"| NeutronAPI
    MachineDeployment -->|"VM 规格"| NovaAPI

    NovaAPI -->|"创建 VM 实例<br/>cloud-init userdata"| ControlPlaneVM
    NovaAPI -->|"创建 VM 实例"| WorkerVM

    ClusterCR -.->|"Watch Status.Phase<br/>Provisioning→Provisioned"| Watcher
    MachineDeployment -.->|"Watch Status.Ready<br/>false→true"| Watcher

    Watcher -->|"检测到 VM Ready 事件"| JobCreator
    JobCreator -->|"创建 Job<br/>volumeMounts: ConfigMap+Secret"| AnsibleJob

    AnsibleJob -->|"挂载到 /etc/ansible"| AnsibleJob
    InventoryCM -->|"挂载到 /inventory"| AnsibleJob
    SSHSecret -->|"挂载到 /root/.ssh"| AnsibleJob

    AnsibleJob -->|"SSH 连接<br/>ansible-playbook -i /inventory/hosts"| ControlPlaneVM
    AnsibleJob -->|"SSH 连接"| WorkerVM

    AnsibleJob -->|"部署 etcd, kube-apiserver<br/>kube-controller-manager"| APIServer
    AnsibleJob -->|"部署 kubelet, containerd"| Kubelet
    AnsibleJob -->|"部署 Calico/Cilium"| CNI

    AnsibleJob -.->|"更新 Job Status<br/>Complete/Failed"| Controller
    Controller -.->|"更新 Cluster CR<br/>Status.Phase=Ready"| ClusterCR
    Controller -.->|"返回 kubeconfig"| APIServer
    APIServer -.->|"集群访问凭据"| User

    style ManagementCluster fill:#e1f5ff
    style CAPI fill:#fff4e1
    style Config fill:#f0f0f0
    style AnsibleController fill:#ffe1f5
    style AnsibleExec fill:#e1ffe1
```

**数据格式说明**：
- **Cluster CR**：定义集群元数据和期望状态
  ```yaml
  apiVersion: cluster.x-k8s.io/v1beta1
  kind: Cluster
  metadata:
    name: tenant-cluster-01
    annotations:
      playbook.zcluster.io/image: "registry.example.com/k8s-playbook:v1.28.0"
      playbook.zcluster.io/execution-mode: "serial"  # serial, parallel, hybrid
  spec:
    clusterNetwork:
      pods: {cidrBlocks: ["10.244.0.0/16"]}
      services: {cidrBlocks: ["10.96.0.0/12"]}
    infrastructureRef:
      apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
      kind: OpenStackCluster
      name: tenant-cluster-01
    controlPlaneRef:
      apiVersion: controlplane.cluster.x-k8s.io/v1beta1
      kind: KubeadmControlPlane
      name: tenant-cluster-01-control-plane
  ```

- **AnsibleConfig ConfigMap**：存储 Ansible 配置和变量
  ```yaml
  apiVersion: v1
  kind: ConfigMap
  metadata:
    name: ansible-config-tenant-cluster-01
  data:
    ansible.cfg: |
      [defaults]
      host_key_checking = False
      retry_files_enabled = False
    vars.yml: |
      kubernetes_version: "1.28.0"
      container_runtime: containerd
      cni_plugin: calico
      pod_network_cidr: "10.244.0.0/16"
    inventory.ini: |
      [control_plane]
      10.0.1.10 ansible_user=ubuntu
      [workers]
      10.0.1.11 ansible_user=ubuntu
      10.0.1.12 ansible_user=ubuntu
  ```

- **AnsiblePlaybookRun CR**：手动触发 Playbook 执行
  ```yaml
  apiVersion: zcluster.io/v1alpha1
  kind: AnsiblePlaybookRun
  metadata:
    name: manual-fix-cluster-01
    namespace: tenant-a
  spec:
    clusterRef:
      name: tenant-cluster-01
    playbookImage: "registry.example.com/k8s-playbook:v1.28.0"
    playbook: "playbooks/fix-networking.yml"  # 镜像内的 playbook 路径
    targetNodes:  # 可选，指定目标节点
      - "10.0.1.10"
      - "10.0.1.11"
    extraVars:  # 可选，额外变量
      debug_mode: "true"
      fix_type: "network"
    ttlSecondsAfterFinished: 3600
  status:
    phase: Running  # Pending, Running, Succeeded, Failed
    startTime: "2024-01-20T10:00:00Z"
    completionTime: null
    jobRef:
      name: ansible-job-manual-fix-cluster-01-abc123
  ```

- **Ansible Job 触发条件**：
  - Cluster CR `Status.Phase` 从 `Provisioning` 变为 `Provisioned`
  - MachineDeployment CR `Status.ReadyReplicas` 达到期望值
  - 节点扩缩容时 `Status.Replicas` 变化
  - 手动创建 AnsiblePlaybookRun CR

### 4.2 组件图
```mermaid
graph TB
    subgraph Portal["PaaS Portal/API"]
        WebUI[Web UI]
        RestAPI[REST API]
    end

    subgraph OrchestrationService["集群编排服务 Go/Rust"]
        APIGateway[API Gateway]
        ClusterController[Cluster Controller]
        QuotaManager[配额管理器]
        AuditLogger[审计日志]
    end

    subgraph ManagementK8s["管理集群 Kubernetes"]
        subgraph CAPIComponents["Cluster API 组件"]
            CAPIManager[CAPI Manager]
            OSProvider[OpenStack Provider]
            BootstrapProvider[Bootstrap Provider]
        end

        subgraph CRDs["自定义资源 CRDs"]
            ClusterCRD[Cluster]
            OSClusterCRD[OpenStackCluster]
            MachineCRD[Machine/MachineDeployment]
            KubeadmCPCRD[KubeadmControlPlane]
            PlaybookRunCRD[AnsiblePlaybookRun<br/>手动触发]
        end

        subgraph AnsibleSystem["Ansible 自动化系统"]
            AnsibleController[Ansible Controller<br/>监听 CR 变更]
            JobManager[Job Manager<br/>创建/管理 Ansible Job]
            SerialExecutor[串行执行器]
            ParallelExecutor[并行执行器]
            AnsiblePod[Ansible Job Pod<br/>使用 Playbook 镜像]
        end

        subgraph ConfigStorage["配置存储"]
            ConfigMap1[ConfigMap<br/>ansible.cfg + vars.yml]
            ConfigMap2[ConfigMap<br/>inventory.ini]
            Secret1[Secret<br/>SSH 私钥]
            Secret2[Secret<br/>OpenStack 凭据]
        end
    end

    subgraph ImageRegistry["镜像仓库"]
        PlaybookImages[Playbook 镜像<br/>k8s-playbook:v1.28.0<br/>k8s-playbook:v1.29.0<br/>custom-playbook:latest]
    end

    subgraph OpenStackEOS["OpenStack EOS 控制平面"]
        Keystone[Keystone<br/>认证]
        Nova[Nova<br/>计算]
        Neutron[Neutron<br/>网络]
        Cinder[Cinder<br/>存储]
    end

    subgraph TargetVMs["目标虚拟机集群"]
        ControlVM1[Control Plane VM 1<br/>etcd + API Server]
        ControlVM2[Control Plane VM 2]
        ControlVM3[Control Plane VM 3]
        WorkerVM1[Worker VM 1<br/>kubelet + containerd]
        WorkerVM2[Worker VM 2]
        WorkerVMN[Worker VM N]
    end

    subgraph Monitoring["监控/日志系统"]
        Prometheus[Prometheus]
        Loki[Loki]
        Grafana[Grafana]
    end

    WebUI --> RestAPI
    RestAPI --> APIGateway
    APIGateway --> ClusterController
    APIGateway --> QuotaManager
    ClusterController --> AuditLogger

    ClusterController -->|"创建/更新 CR<br/>指定 playbook 镜像"| ClusterCRD
    ClusterController -->|"创建/更新 CR"| OSClusterCRD
    ClusterController -->|"创建/更新 CR"| MachineCRD
    ClusterController -->|"创建 ConfigMap"| ConfigMap1
    ClusterController -->|"创建 ConfigMap"| ConfigMap2
    ClusterController -->|"创建 Secret"| Secret1

    CAPIManager -->|"调和"| ClusterCRD
    CAPIManager -->|"调和"| OSClusterCRD
    CAPIManager -->|"调和"| MachineCRD
    OSProvider -->|"调用 API"| Nova
    OSProvider -->|"调用 API"| Neutron
    OSProvider -->|"调用 API"| Cinder
    OSProvider -->|"认证"| Keystone

    ClusterCRD -.->|"Watch 事件"| AnsibleController
    MachineCRD -.->|"Watch 事件"| AnsibleController
    PlaybookRunCRD -.->|"手动触发"| AnsibleController

    AnsibleController -->|"触发创建"| JobManager
    JobManager -->|"串行策略"| SerialExecutor
    JobManager -->|"并行策略"| ParallelExecutor
    SerialExecutor -->|"创建 Job"| AnsiblePod
    ParallelExecutor -->|"创建多个 Job"| AnsiblePod

    PlaybookImages -->|"拉取镜像"| AnsiblePod
    ConfigMap1 -->|"挂载"| AnsiblePod
    ConfigMap2 -->|"挂载"| AnsiblePod
    Secret1 -->|"挂载"| AnsiblePod

    AnsiblePod -->|"SSH 连接执行"| ControlVM1
    AnsiblePod -->|"SSH 连接执行"| ControlVM2
    AnsiblePod -->|"SSH 连接执行"| ControlVM3
    AnsiblePod -->|"SSH 连接执行"| WorkerVM1
    AnsiblePod -->|"SSH 连接执行"| WorkerVM2
    AnsiblePod -->|"SSH 连接执行"| WorkerVMN

    Nova -->|"创建实例"| ControlVM1
    Nova -->|"创建实例"| ControlVM2
    Nova -->|"创建实例"| ControlVM3
    Nova -->|"创建实例"| WorkerVM1
    Nova -->|"创建实例"| WorkerVM2
    Nova -->|"创建实例"| WorkerVMN

    ClusterController -->|"指标"| Prometheus
    AnsiblePod -->|"日志"| Loki
    CAPIManager -->|"指标"| Prometheus
    Prometheus --> Grafana
    Loki --> Grafana

    style ManagementK8s fill:#e1f5ff
    style CAPIComponents fill:#fff4e1
    style AnsibleSystem fill:#e1ffe1
    style ConfigStorage fill:#f0f0f0
    style OpenStackEOS fill:#ffe1e1
    style TargetVMs fill:#f5e1ff
    style ImageRegistry fill:#fffacd
```

**组件说明**：

1. **PaaS Portal/API**：租户交互入口，提供 Web UI 和 REST API
2. **集群编排服务**：核心业务逻辑，负责集群生命周期管理、配额控制、审计
3. **管理集群 Kubernetes**：
   - **Cluster API 组件**：CAPI Manager 调和集群 CR，OpenStack Provider 对接 EOS
   - **Ansible 自动化系统**：
     - **Ansible Controller**：监听 Cluster/Machine/AnsiblePlaybookRun CR 的 Status 变化
     - **Job Manager**：根据 CR 状态和执行策略创建对应的 Ansible Job
     - **串行/并行执行器**：根据配置选择执行策略
     - **Ansible Job Pod**：使用指定的 Playbook 镜像执行，从 ConfigMap 加载配置，通过 Secret 中的 SSH 密钥连接 VM
   - **配置存储**：ConfigMap 存储 Ansible 配置和 inventory，Secret 存储敏感信息
   - **AnsiblePlaybookRun CR**：支持手动触发 Playbook 执行，用于调试和非 VM 创建场景
4. **镜像仓库**：存储不同版本的 Playbook 镜像，支持自定义镜像
5. **OpenStack EOS**：底层 IaaS，提供计算、网络、存储资源
6. **目标虚拟机集群**：由 CAPI 创建的 VM，通过 Ansible 安装 Kubernetes 组件
7. **监控/日志系统**：收集集群编排服务、CAPI、Ansible 的指标和日志

### 4.3 序列图
```mermaid
sequenceDiagram
    actor Tenant as 租户
    participant Portal as PaaS Portal
    participant Orchestration as 集群编排服务
    participant QuotaValidator as 配额校验器
    participant K8sAPI as 管理集群 API Server
    participant CAPIController as CAPI Controller
    participant AnsibleController as Ansible Controller
    participant OpenStack as OpenStack API
    participant VM as 虚拟机
    participant AnsibleJob as Ansible Job Pod
    participant TargetCluster as 目标 K8s 集群

    Tenant->>Portal: POST /clusters<br/>{name, nodes, k8s_version}
    Portal->>Orchestration: 转发集群创建请求
    Orchestration->>QuotaValidator: 校验租户配额
    QuotaValidator-->>Orchestration: 配额检查通过

    Note over Orchestration,K8sAPI: 创建 Cluster API 资源
    Orchestration->>K8sAPI: 创建 Cluster CR
    Orchestration->>K8sAPI: 创建 OpenStackCluster CR
    Orchestration->>K8sAPI: 创建 MachineDeployment CR
    Orchestration->>K8sAPI: 创建 KubeadmControlPlane CR

    Note over Orchestration,K8sAPI: 创建 Ansible 配置
    Orchestration->>K8sAPI: 创建 ConfigMap<br/>(ansible.cfg, vars.yml)
    Orchestration->>K8sAPI: 创建 ConfigMap<br/>(inventory.ini)
    Orchestration->>K8sAPI: 创建 Secret<br/>(SSH 私钥)

    K8sAPI-->>Orchestration: 资源创建成功
    Orchestration-->>Portal: 返回集群 ID 和状态
    Portal-->>Tenant: 集群创建中...

    Note over CAPIController,OpenStack: CAPI 调和循环
    CAPIController->>K8sAPI: Watch Cluster CR
    K8sAPI-->>CAPIController: Cluster Status: Provisioning
    CAPIController->>OpenStack: 创建网络/子网/安全组
    OpenStack-->>CAPIController: 网络资源创建成功
    CAPIController->>OpenStack: 创建控制面 VM (3台)
    OpenStack-->>CAPIController: VM 创建成功
    CAPIController->>OpenStack: 创建工作节点 VM (N台)
    OpenStack-->>CAPIController: VM 创建成功

    OpenStack->>VM: 启动 VM + cloud-init
    VM->>VM: 执行 cloud-init<br/>配置 SSH、网络

    CAPIController->>K8sAPI: 更新 Cluster CR<br/>Status.Phase=Provisioned
    CAPIController->>K8sAPI: 更新 MachineDeployment<br/>Status.ReadyReplicas=N

    Note over AnsibleController,AnsibleJob: Ansible 自动化流程
    AnsibleController->>K8sAPI: Watch Cluster CR Status
    K8sAPI-->>AnsibleController: 检测到 Status.Phase<br/>Provisioning→Provisioned
    AnsibleController->>K8sAPI: Watch MachineDeployment Status
    K8sAPI-->>AnsibleController: 检测到 ReadyReplicas=N

    AnsibleController->>AnsibleController: 判断触发条件满足
    AnsibleController->>K8sAPI: 创建 Ansible Job<br/>volumeMounts: ConfigMap+Secret

    K8sAPI->>AnsibleJob: 启动 Job Pod
    AnsibleJob->>AnsibleJob: 挂载 ConfigMap<br/>(ansible.cfg, vars.yml, inventory)
    AnsibleJob->>AnsibleJob: 挂载 Secret<br/>(SSH 私钥)
    AnsibleJob->>AnsibleJob: 使用 Playbook 镜像启动<br/>镜像内包含所有 Playbook

    Note over AnsibleJob,TargetCluster: 执行 Kubernetes 安装
    AnsibleJob->>VM: SSH 连接控制面节点
    AnsibleJob->>VM: 执行 Playbook<br/>安装 etcd, kube-apiserver<br/>kube-controller-manager, kube-scheduler
    VM->>TargetCluster: 启动 Kubernetes 控制面

    AnsibleJob->>VM: SSH 连接工作节点
    AnsibleJob->>VM: 执行 Playbook<br/>安装 kubelet, containerd, CNI
    VM->>TargetCluster: 工作节点加入集群

    AnsibleJob->>TargetCluster: 验证集群状态<br/>kubectl get nodes
    TargetCluster-->>AnsibleJob: All nodes Ready

    AnsibleJob->>K8sAPI: 更新 Job Status<br/>Complete
    K8sAPI-->>AnsibleController: Job 完成通知
    AnsibleController->>K8sAPI: 更新 Cluster CR<br/>Status.Phase=Ready<br/>Status.ControlPlaneReady=true

    Note over Orchestration,Tenant: 返回集群访问凭据
    Orchestration->>K8sAPI: Watch Cluster CR Status
    K8sAPI-->>Orchestration: Status.Phase=Ready
    Orchestration->>TargetCluster: 获取 kubeconfig
    TargetCluster-->>Orchestration: 返回 kubeconfig
    Orchestration->>Portal: 推送集群就绪事件
    Portal->>Tenant: 集群创建成功<br/>返回 kubeconfig

    Note over Tenant,TargetCluster: 租户可以访问集群
    Tenant->>TargetCluster: kubectl --kubeconfig=xxx<br/>get pods
```

**序列说明**：

1. **集群创建阶段**：租户通过 Portal 提交请求，编排服务校验配额后创建 CAPI CR 和 Ansible 配置
2. **VM 创建阶段**：CAPI Controller 调和 CR，调用 OpenStack API 创建 VM，更新 CR 状态
3. **Ansible 触发阶段**：Ansible Controller 监听 CR 状态变化，检测到 VM Ready 后创建 Ansible Job
4. **Kubernetes 安装阶段**：Ansible Job Pod 从 ConfigMap 加载配置，通过 SSH 连接 VM 执行 Playbook
5. **集群就绪阶段**：Ansible Job 完成后更新 CR 状态，编排服务获取 kubeconfig 返回给租户

**变更监听机制**：
- Ansible Controller 使用 Kubernetes Informer 机制监听 Cluster CR 和 MachineDeployment CR
- 触发条件：
  - 新集群创建：`Status.Phase` 从 `Provisioning` 变为 `Provisioned`
  - 节点扩容：`MachineDeployment.Status.Replicas` 增加
  - 节点缩容：`MachineDeployment.Status.Replicas` 减少（触发节点清理 Playbook）
  - 集群升级：`Cluster.Spec.KubernetesVersion` 变化（触发升级 Playbook）

## 5. 配置示例

### 5.1 Cluster API CR 示例

**Cluster CR**：
```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: Cluster
metadata:
  name: tenant-prod-cluster-01
  namespace: tenant-a
  labels:
    tenant: tenant-a
    environment: production
spec:
  clusterNetwork:
    pods:
      cidrBlocks:
        - 10.244.0.0/16
    services:
      cidrBlocks:
        - 10.96.0.0/12
  infrastructureRef:
    apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
    kind: OpenStackCluster
    name: tenant-prod-cluster-01
  controlPlaneRef:
    apiVersion: controlplane.cluster.x-k8s.io/v1beta1
    kind: KubeadmControlPlane
    name: tenant-prod-cluster-01-control-plane
status:
  phase: Provisioned  # Pending -> Provisioning -> Provisioned -> Ready
  controlPlaneReady: false
  infrastructureReady: true
```

**OpenStackCluster CR**：
```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
kind: OpenStackCluster
metadata:
  name: tenant-prod-cluster-01
  namespace: tenant-a
spec:
  cloudName: openstack-eos
  identityRef:
    name: tenant-a-cloud-credentials
    kind: Secret
  managedSecurityGroups: true
  allowAllInClusterTraffic: true
  network:
    name: tenant-a-network
  subnet:
    name: tenant-a-subnet
  externalNetworkId: public-network-id
  dnsNameservers:
    - 8.8.8.8
    - 8.8.4.4
status:
  ready: true
  network:
    id: network-uuid
    subnet:
      id: subnet-uuid
```

**KubeadmControlPlane CR**：
```yaml
apiVersion: controlplane.cluster.x-k8s.io/v1beta1
kind: KubeadmControlPlane
metadata:
  name: tenant-prod-cluster-01-control-plane
  namespace: tenant-a
spec:
  replicas: 3
  version: v1.28.0
  machineTemplate:
    infrastructureRef:
      apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
      kind: OpenStackMachineTemplate
      name: tenant-prod-cluster-01-control-plane
  kubeadmConfigSpec:
    initConfiguration:
      nodeRegistration:
        name: '{{ local_hostname }}'
        kubeletExtraArgs:
          cloud-provider: external
    joinConfiguration:
      nodeRegistration:
        name: '{{ local_hostname }}'
        kubeletExtraArgs:
          cloud-provider: external
status:
  ready: true
  replicas: 3
  readyReplicas: 3
  updatedReplicas: 3
```

**MachineDeployment CR**：
```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: MachineDeployment
metadata:
  name: tenant-prod-cluster-01-workers
  namespace: tenant-a
spec:
  clusterName: tenant-prod-cluster-01
  replicas: 5
  selector:
    matchLabels:
      cluster.x-k8s.io/cluster-name: tenant-prod-cluster-01
      cluster.x-k8s.io/deployment-name: tenant-prod-cluster-01-workers
  template:
    spec:
      clusterName: tenant-prod-cluster-01
      version: v1.28.0
      bootstrap:
        configRef:
          apiVersion: bootstrap.cluster.x-k8s.io/v1beta1
          kind: KubeadmConfigTemplate
          name: tenant-prod-cluster-01-workers
      infrastructureRef:
        apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
        kind: OpenStackMachineTemplate
        name: tenant-prod-cluster-01-workers
status:
  phase: Running
  replicas: 5
  readyReplicas: 5
  availableReplicas: 5
```

**OpenStackMachineTemplate CR**：
```yaml
apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
kind: OpenStackMachineTemplate
metadata:
  name: tenant-prod-cluster-01-workers
  namespace: tenant-a
spec:
  template:
    spec:
      flavor: m1.large
      image: ubuntu-22.04-k8s-v1.28.0
      sshKeyName: tenant-a-keypair
      cloudName: openstack-eos
      identityRef:
        name: tenant-a-cloud-credentials
        kind: Secret
      securityGroups:
        - name: tenant-a-worker-sg
```

### 5.2 Ansible 配置示例

**AnsibleConfig ConfigMap**：
```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: ansible-config-tenant-prod-cluster-01
  namespace: tenant-a
  labels:
    cluster: tenant-prod-cluster-01
    component: ansible
data:
  ansible.cfg: |
    [defaults]
    host_key_checking = False
    retry_files_enabled = False
    timeout = 30
    forks = 10
    gathering = smart
    fact_caching = jsonfile
    fact_caching_connection = /tmp/ansible_facts
    fact_caching_timeout = 3600

    [ssh_connection]
    ssh_args = -o ControlMaster=auto -o ControlPersist=60s
    pipelining = True

  vars.yml: |
    # Kubernetes 版本配置
    kubernetes_version: "1.28.0"
    kubernetes_cni_version: "1.2.0"

    # 容器运行时配置
    container_runtime: containerd
    containerd_version: "1.7.2"

    # CNI 插件配置
    cni_plugin: calico
    calico_version: "v3.26.1"
    pod_network_cidr: "10.244.0.0/16"

    # etcd 配置
    etcd_version: "3.5.9"
    etcd_data_dir: "/var/lib/etcd"

    # API Server 配置
    apiserver_advertise_address: "{{ ansible_default_ipv4.address }}"
    apiserver_bind_port: 6443
    service_cluster_ip_range: "10.96.0.0/12"

    # 证书配置
    cert_validity_days: 3650

    # 监控配置
    enable_metrics_server: true
    enable_prometheus: false

    # 日志配置
    enable_logging: true
    log_level: info

  inventory.ini: |
    [control_plane]
    control-plane-1 ansible_host=10.0.1.10 ansible_user=ubuntu
    control-plane-2 ansible_host=10.0.1.11 ansible_user=ubuntu
    control-plane-3 ansible_host=10.0.1.12 ansible_user=ubuntu

    [workers]
    worker-1 ansible_host=10.0.1.20 ansible_user=ubuntu
    worker-2 ansible_host=10.0.1.21 ansible_user=ubuntu
    worker-3 ansible_host=10.0.1.22 ansible_user=ubuntu
    worker-4 ansible_host=10.0.1.23 ansible_user=ubuntu
    worker-5 ansible_host=10.0.1.24 ansible_user=ubuntu

    [k8s_cluster:children]
    control_plane
    workers

    [k8s_cluster:vars]
    ansible_python_interpreter=/usr/bin/python3
```

**SSH Secret**：
```yaml
apiVersion: v1
kind: Secret
metadata:
  name: ansible-ssh-key-tenant-prod-cluster-01
  namespace: tenant-a
  labels:
    cluster: tenant-prod-cluster-01
    component: ansible
type: kubernetes.io/ssh-auth
data:
  ssh-privatekey: LS0tLS1CRUdJTi... # Base64 编码的 SSH 私钥
```

**Ansible Job 示例**：
```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: ansible-install-tenant-prod-cluster-01
  namespace: tenant-a
  labels:
    cluster: tenant-prod-cluster-01
    component: ansible
    operation: install
  annotations:
    execution-mode: "serial"  # serial, parallel, hybrid
spec:
  backoffLimit: 3
  ttlSecondsAfterFinished: 3600
  template:
    metadata:
      labels:
        cluster: tenant-prod-cluster-01
        component: ansible
    spec:
      restartPolicy: OnFailure
      serviceAccountName: ansible-runner
      containers:
      - name: ansible
        image: registry.example.com/k8s-playbook:v1.28.0  # Playbook 镜像
        command:
        - /bin/bash
        - -c
        - |
          set -e

          # 配置 SSH
          mkdir -p /root/.ssh
          cp /ssh-key/ssh-privatekey /root/.ssh/id_rsa
          chmod 600 /root/.ssh/id_rsa

          # Playbook 已在镜像内，直接执行
          cd /playbooks

          # 执行安装
          ansible-playbook -i /inventory/inventory.ini \
            -e @/config/vars.yml \
            playbooks/install-kubernetes.yml

          # 验证集群
          ansible-playbook -i /inventory/inventory.ini \
            playbooks/verify-cluster.yml
        env:
        - name: ANSIBLE_CONFIG
          value: /config/ansible.cfg
        - name: CLUSTER_NAME
          value: tenant-prod-cluster-01
        - name: EXECUTION_MODE
          value: serial
        volumeMounts:
        - name: ansible-config
          mountPath: /config
          readOnly: true
        - name: inventory
          mountPath: /inventory
          readOnly: true
        - name: ssh-key
          mountPath: /ssh-key
          readOnly: true
      volumes:
      - name: ansible-config
        configMap:
          name: ansible-config-tenant-prod-cluster-01
          items:
          - key: ansible.cfg
            path: ansible.cfg
          - key: vars.yml
            path: vars.yml
      - name: inventory
        configMap:
          name: ansible-config-tenant-prod-cluster-01
          items:
          - key: inventory.ini
            path: inventory.ini
      - name: ssh-key
        secret:
          secretName: ansible-ssh-key-tenant-prod-cluster-01
          defaultMode: 0600
```

**Playbook 镜像 Dockerfile 示例**：
```dockerfile
FROM python:3.11-slim

# 安装 Ansible 和依赖
RUN pip install --no-cache-dir \
    ansible==8.5.0 \
    ansible-core==2.15.5 \
    jinja2 \
    netaddr \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        openssh-client \
        sshpass \
        git \
        curl \
    && rm -rf /var/lib/apt/lists/*

# 安装 kubectl 和 kubeadm（用于验证和操作）
RUN curl -LO "https://dl.k8s.io/release/v1.28.0/bin/linux/amd64/kubectl" \
    && chmod +x kubectl \
    && mv kubectl /usr/local/bin/

# 复制 Playbook 文件
COPY playbooks/ /playbooks/
COPY roles/ /playbooks/roles/
COPY ansible.cfg /playbooks/ansible.cfg

WORKDIR /playbooks

# 验证 Playbook 语法
RUN ansible-playbook --syntax-check playbooks/*.yml

CMD ["/bin/bash"]
```

### 5.3 Ansible Controller 监听逻辑说明

Ansible Controller 的核心监听逻辑包括：

1. **监听 Cluster CR 变化**：
   - 获取 Playbook 镜像和执行模式（serial/parallel/hybrid）
   - 检查 Cluster 状态，当 VM 已创建但 Kubernetes 未安装时触发安装 Job

2. **监听 MachineDeployment 变化**：
   - 检测节点扩容：`Status.ReadyReplicas < Spec.Replicas` 时触发节点加入 Job
   - 检测节点缩容：`Status.ReadyReplicas > Spec.Replicas` 时触发节点清理 Job

3. **处理节点扩容**：
   - **串行模式**：创建单个 Job，按顺序处理所有新节点
   - **并行模式**：为每个新节点创建独立的 Job
   - **混合模式**：控制面节点串行，工作节点并行（限制并发数）

4. **Job 创建逻辑**：
   - 串行执行时检查是否有正在运行的 Job，避免并发冲突
   - 使用指定的 Playbook 镜像创建 Job
   - 挂载 ConfigMap 和 Secret 到 Job Pod

5. **手动触发支持**：
   - 通过 AnsiblePlaybookRun CR 手动触发 Playbook 执行
   - 支持指定目标集群、Playbook 镜像、执行参数、目标节点

## 6. 场景策略

本节描述系统在各种异常和特殊场景下的处理策略，确保集群生命周期管理的健壮性和可恢复性。

### 6.1 VM 故障与基础设施异常处理

**场景描述**：
- VM 被人为关机或删除
- OpenStack 网络故障或网络被删除
- 存储卷故障或被删除
- OpenStack 服务不可用

**错误检测机制**：

1. **CAPI Controller 层面检测**：
   - OpenStack Provider 定期调和 Machine CR，检查 VM 实例状态
   - 检测到 VM 不存在或状态异常时，更新 Machine CR Status
   - 网络/存储资源异常时，OpenStackCluster CR Status 反映错误

2. **Ansible Controller 层面检测**：
   - Ansible Job 执行时 SSH 连接失败
   - Playbook 执行过程中检测到节点不可达
   - 健康检查 Playbook 定期验证节点状态

**状态反馈流程**：

```mermaid
sequenceDiagram
    participant CAPI as CAPI Controller
    participant Machine as Machine CR
    participant Ansible as Ansible Controller
    participant Cluster as Cluster CR
    participant Alert as 告警系统

    CAPI->>Machine: 调和循环检查 VM 状态
    Machine-->>CAPI: VM 不存在或关机
    CAPI->>Machine: 更新 Status.Phase=Failed<br/>Status.FailureReason=VMDeleted
    Machine->>Ansible: Watch 事件触发
    Ansible->>Ansible: 检查 FailureReason

    alt VM 被删除
        Ansible->>Cluster: 更新 Status.Conditions<br/>Type=NodeLost, Reason=VMDeleted
        Ansible->>Alert: 发送告警事件
    else VM 关机
        Ansible->>Cluster: 更新 Status.Conditions<br/>Type=NodeDown, Reason=VMPoweredOff
        Ansible->>Alert: 发送告警事件
    else 网络故障
        Ansible->>Cluster: 更新 Status.Conditions<br/>Type=NetworkFailure
        Ansible->>Alert: 发送告警事件
    end
```

**Cluster CR Status 设计**：

```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: Cluster
metadata:
  name: tenant-cluster-01
status:
  phase: Degraded  # Ready, Provisioning, Degraded, Failed
  conditions:
  - type: Ready
    status: "False"
    reason: NodeLost
    message: "Control plane node 10.0.1.10 VM was deleted"
    lastTransitionTime: "2024-01-20T10:30:00Z"
  - type: ControlPlaneReady
    status: "False"
    reason: InsufficientReplicas
    message: "Expected 3 control plane nodes, found 2"
    lastTransitionTime: "2024-01-20T10:30:00Z"
  - type: InfrastructureReady
    status: "True"
    reason: OpenStackReady
    lastTransitionTime: "2024-01-20T09:00:00Z"
  failureReason: "VMDeletionDetected"
  failureMessage: "VM instance i-abc123 for machine tenant-cluster-01-control-plane-0 was deleted from OpenStack"
  observedGeneration: 5
```

**修复策略**：

1. **自动修复（默认启用）**：
   ```yaml
   apiVersion: cluster.x-k8s.io/v1beta1
   kind: Cluster
   metadata:
     annotations:
       repair.zcluster.io/auto-heal: "true"  # 启用自动修复
       repair.zcluster.io/max-retries: "3"   # 最大重试次数
       repair.zcluster.io/retry-interval: "5m"  # 重试间隔
   ```

   - **VM 删除**：CAPI Controller 自动重建 VM，Ansible Controller 检测到新 VM Ready 后触发安装 Job
   - **VM 关机**：CAPI Controller 尝试调用 OpenStack API 启动 VM，失败则重建
   - **网络故障**：CAPI Controller 尝试修复网络配置，失败则告警等待人工介入

2. **手动修复**：
   - 通过 AnsiblePlaybookRun CR 触发修复 Playbook
   - 示例：
   ```yaml
   apiVersion: zcluster.io/v1alpha1
   kind: AnsiblePlaybookRun
   metadata:
     name: repair-node-10-0-1-10
   spec:
     clusterRef:
       name: tenant-cluster-01
     playbookImage: "registry.example.com/k8s-playbook:v1.28.0"
     playbook: "playbooks/repair-node.yml"
     targetNodes:
       - "10.0.1.10"
     extraVars:
       repair_action: "rejoin"  # rejoin, reinstall, remove
   ```

3. **降级运行**：
   - 控制面节点数量不足时，集群标记为 Degraded 但继续运行
   - 工作节点丢失时，工作负载自动迁移到其他节点
   - 告警通知运维人员介入



**告警集成**：

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: alert-config
  namespace: zcluster-system
data:
  alert-rules.yml: |
    groups:
    - name: cluster-health
      rules:
      - alert: VMDeleted
        expr: cluster_vm_deleted == 1
        for: 1m
        labels:
          severity: critical
        annotations:
          summary: "VM deleted for cluster {{ $labels.cluster }}"
          description: "Machine {{ $labels.machine }} VM was deleted"

      - alert: NodeDown
        expr: cluster_node_down == 1
        for: 5m
        labels:
          severity: warning
        annotations:
          summary: "Node down for cluster {{ $labels.cluster }}"
          description: "Node {{ $labels.node }} is not responding"
```

### 6.2 自定义 Bootstrap 资源与状态追踪

**场景描述**：
- 需要自定义 Kubernetes 集群的初始化流程
- 替代默认的 KubeadmControlPlane，使用 Ansible 完全控制集群安装
- 需要详细的状态追踪和重试机制

**自定义 Bootstrap 资源设计**：

```yaml
apiVersion: bootstrap.zcluster.io/v1alpha1
kind: AnsibleBootstrap
metadata:
  name: tenant-cluster-01-bootstrap
  namespace: tenant-a
  ownerReferences:
  - apiVersion: cluster.x-k8s.io/v1beta1
    kind: Cluster
    name: tenant-cluster-01
spec:
  clusterRef:
    name: tenant-cluster-01
  playbookImage: "registry.example.com/k8s-playbook:v1.28.0"

  # Bootstrap 阶段定义
  phases:
  - name: pre-flight
    playbook: "playbooks/pre-flight-check.yml"
    description: "Pre-flight checks for all nodes"
    timeout: "10m"

  - name: install-control-plane
    playbook: "playbooks/install-control-plane.yml"
    description: "Install Kubernetes control plane"
    timeout: "30m"
    dependsOn:
    - pre-flight

  - name: install-cni
    playbook: "playbooks/install-cni.yml"
    description: "Install CNI plugin"
    timeout: "10m"
    dependsOn:
    - install-control-plane

  - name: join-workers
    playbook: "playbooks/join-workers.yml"
    description: "Join worker nodes to cluster"
    timeout: "20m"
    dependsOn:
    - install-cni

  - name: post-install
    playbook: "playbooks/post-install.yml"
    description: "Post-installation configuration"
    timeout: "15m"
    dependsOn:
    - join-workers

  # 重试配置
  retryPolicy:
    maxRetries: 3
    retryInterval: "5m"
    backoffMultiplier: 2  # 指数退避：5m, 10m, 20m

  # 配置引用
  configMapRef:
    name: ansible-config-tenant-cluster-01
  secretRef:
    name: ansible-ssh-key-tenant-cluster-01

status:
  phase: Running  # Pending, Running, Succeeded, Failed, Retrying
  observedGeneration: 1

  # 当前执行的阶段
  currentPhase: install-cni

  # 所有阶段的执行历史
  phaseHistory:
  - name: pre-flight
    phase: Succeeded
    attempts:
    - attemptNumber: 1
      startTime: "2024-01-20T10:00:00Z"
      completionTime: "2024-01-20T10:05:00Z"
      jobRef:
        name: ansible-job-pre-flight-abc123
      status: Succeeded
      message: "Pre-flight checks passed"

  - name: install-control-plane
    phase: Succeeded
    attempts:
    - attemptNumber: 1
      startTime: "2024-01-20T10:05:00Z"
      completionTime: "2024-01-20T10:25:00Z"
      jobRef:
        name: ansible-job-install-control-plane-def456
      status: Succeeded
      message: "Control plane installed successfully"

  - name: install-cni
    phase: Running
    attempts:
    - attemptNumber: 1
      startTime: "2024-01-20T10:25:00Z"
      completionTime: null
      jobRef:
        name: ansible-job-install-cni-ghi789
      status: Running
      message: "Installing Calico CNI"

  # 整体条件
  conditions:
  - type: Ready
    status: "False"
    reason: InProgress
    message: "Bootstrap in progress: install-cni phase running"
    lastTransitionTime: "2024-01-20T10:25:00Z"
  - type: PreFlightChecksPassed
    status: "True"
    reason: Succeeded
    lastTransitionTime: "2024-01-20T10:05:00Z"
  - type: ControlPlaneReady
    status: "True"
    reason: Succeeded
    lastTransitionTime: "2024-01-20T10:25:00Z"

  # 重试统计
  retryCount: 0
  lastRetryTime: null

  # 失败信息（如果有）
  failureReason: null
  failureMessage: null
```



**使用示例**：

在 Cluster CR 中引用 AnsibleBootstrap：

```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: Cluster
metadata:
  name: tenant-cluster-01
  namespace: tenant-a
spec:
  clusterNetwork:
    pods: {cidrBlocks: ["10.244.0.0/16"]}
    services: {cidrBlocks: ["10.96.0.0/12"]}
  infrastructureRef:
    apiVersion: infrastructure.cluster.x-k8s.io/v1alpha7
    kind: OpenStackCluster
    name: tenant-cluster-01
  controlPlaneRef:
    apiVersion: bootstrap.zcluster.io/v1alpha1
    kind: AnsibleBootstrap
    name: tenant-cluster-01-bootstrap
```

**状态查询示例**：

```bash
# 查看 bootstrap 整体状态
kubectl get ansiblebootstrap tenant-cluster-01-bootstrap -n tenant-a

# 查看详细状态
kubectl describe ansiblebootstrap tenant-cluster-01-bootstrap -n tenant-a

# 查看某个阶段的执行历史
kubectl get ansiblebootstrap tenant-cluster-01-bootstrap -n tenant-a \
  -o jsonpath='{.status.phaseHistory[?(@.name=="install-control-plane")]}'

# 查看所有重试记录
kubectl get ansiblebootstrap tenant-cluster-01-bootstrap -n tenant-a \
  -o jsonpath='{.status.phaseHistory[*].attempts[*]}'
```

**优势**：
1. **完整的状态追踪**：每个阶段的每次尝试都有详细记录
2. **可回溯**：可以查看历史执行记录，便于故障排查
3. **灵活的重试策略**：支持指数退避，避免频繁重试
4. **阶段依赖管理**：确保阶段按正确顺序执行
5. **与 CAPI 集成**：可作为 controlPlaneRef 使用，完全替代 KubeadmControlPlane




### 6.3 管理集群自管理能力

**场景描述**：
- 项目安装后，管理集群需要具备自我管理能力
- 管理集群的配置变更、版本升级、节点扩缩容都通过相同的 Playbook 机制管理
- 实现"自己管理自己"的能力，确保管理集群和租户集群使用统一的管理方式

**自管理初始化流程**：

```mermaid
flowchart TB
    Start[项目安装] --> DetectNodes[检测当前集群节点]
    DetectNodes --> GenInventory[生成 Inventory]
    GenInventory --> CreateCM[创建 ConfigMap<br/>ansible-config-management-cluster-self]
    CreateCM --> CreateClusterCR[创建 Cluster CR<br/>self-managed: true]
    CreateClusterCR --> Ready[管理集群自管理就绪]

    style Start fill:#e1f5ff
    style Ready fill:#e1ffe1
```

**自管理配置变更流程**：

```mermaid
sequenceDiagram
    actor Admin as 管理员
    participant Portal as 管理界面
    participant AnsibleRun as AnsiblePlaybookRun CR
    participant Controller as Ansible Controller
    participant Job as Ansible Job
    participant MgmtCluster as 管理集群节点

    Admin->>Portal: 请求配置变更<br/>(如添加监控、更新证书)
    Portal->>AnsibleRun: 创建 AnsiblePlaybookRun CR<br/>clusterRef: management-cluster-self
    AnsibleRun->>Controller: Watch 事件触发
    Controller->>Job: 创建 Ansible Job<br/>playbook: update-config.yml
    Job->>MgmtCluster: SSH 连接管理集群节点
    Job->>MgmtCluster: 执行配置变更 Playbook
    MgmtCluster-->>Job: 配置应用成功
    Job->>AnsibleRun: 更新 Status=Succeeded
    AnsibleRun->>Portal: 状态更新通知
    Portal->>Admin: 配置变更完成
```

**自管理版本升级流程**：

```mermaid
flowchart TB
    Start[管理员触发升级] --> UpdateCR[更新 Cluster CR<br/>spec.version: v1.29.0]
    UpdateCR --> AnsibleWatch[Ansible Controller<br/>检测版本变化]
    AnsibleWatch --> CreateJob[创建升级 Job<br/>串行执行]

    CreateJob --> UpgradeCP1[升级控制面节点 1]
    UpgradeCP1 --> VerifyCP1{验证节点 1}
    VerifyCP1 -->|成功| UpgradeCP2[升级控制面节点 2]
    VerifyCP1 -->|失败| Rollback1[回滚节点 1]

    UpgradeCP2 --> VerifyCP2{验证节点 2}
    VerifyCP2 -->|成功| UpgradeCP3[升级控制面节点 3]
    VerifyCP2 -->|失败| Rollback2[回滚节点 2]

    UpgradeCP3 --> VerifyCP3{验证节点 3}
    VerifyCP3 -->|成功| UpgradeWorkers[升级工作节点<br/>并行执行]
    VerifyCP3 -->|失败| Rollback3[回滚节点 3]

    UpgradeWorkers --> VerifyAll{验证所有节点}
    VerifyAll -->|成功| UpdateStatus[更新 Cluster CR<br/>Status.Phase=Ready]
    VerifyAll -->|失败| RollbackAll[回滚所有变更]

    UpdateStatus --> Complete[升级完成]

    style Start fill:#e1f5ff
    style Complete fill:#e1ffe1
    style Rollback1 fill:#ffe1e1
    style Rollback2 fill:#ffe1e1
    style Rollback3 fill:#ffe1e1
    style RollbackAll fill:#ffe1e1
```

**自管理节点扩容流程**：

```mermaid
sequenceDiagram
    actor Admin as 管理员
    participant Portal as 管理界面
    participant ClusterCR as Cluster CR
    participant CAPI as CAPI Controller
    participant OpenStack as OpenStack
    participant Ansible as Ansible Controller
    participant Job as Ansible Job
    participant NewNode as 新节点

    Admin->>Portal: 请求扩容管理集群<br/>增加 2 个工作节点
    Portal->>ClusterCR: 更新 MachineDeployment<br/>replicas: 5 -> 7
    ClusterCR->>CAPI: Watch 事件触发
    CAPI->>OpenStack: 创建 2 个新 VM
    OpenStack->>NewNode: 启动 VM + cloud-init
    CAPI->>ClusterCR: 更新 Status<br/>ReadyReplicas: 5 -> 7

    ClusterCR->>Ansible: Watch 事件触发<br/>检测到节点增加
    Ansible->>Ansible: 更新 Inventory ConfigMap<br/>添加新节点 IP
    Ansible->>Job: 创建 Ansible Job<br/>playbook: join-nodes.yml
    Job->>NewNode: SSH 连接新节点
    Job->>NewNode: 执行加入集群 Playbook
    NewNode-->>Job: 节点加入成功
    Job->>ClusterCR: 更新 Status<br/>所有节点 Ready
    ClusterCR->>Portal: 状态更新通知
    Portal->>Admin: 扩容完成
```

**关键配置示例**：

管理集群 Cluster CR：
```yaml
apiVersion: cluster.x-k8s.io/v1beta1
kind: Cluster
metadata:
  name: management-cluster-self
  namespace: zcluster-system
  labels:
    cluster-type: management
    self-managed: "true"
  annotations:
    playbook.zcluster.io/image: "registry.example.com/k8s-playbook:v1.28.0"
    playbook.zcluster.io/execution-mode: "serial"
spec:
  clusterNetwork:
    pods: {cidrBlocks: ["10.244.0.0/16"]}
    services: {cidrBlocks: ["10.96.0.0/12"]}
status:
  phase: Ready
  controlPlaneReady: true
  infrastructureReady: true
```

手动触发配置变更：
```yaml
apiVersion: zcluster.io/v1alpha1
kind: AnsiblePlaybookRun
metadata:
  name: update-mgmt-cluster-monitoring
  namespace: zcluster-system
spec:
  clusterRef:
    name: management-cluster-self
  playbookImage: "registry.example.com/k8s-playbook:v1.28.0"
  playbook: "playbooks/update-monitoring.yml"
  extraVars:
    monitoring_enabled: "true"
    prometheus_retention: "30d"
```

**优势**：
1. **统一管理**：管理集群和租户集群使用相同的管理机制，降低运维复杂度
2. **自动化**：配置变更、版本升级、节点扩缩容都通过声明式 API 触发
3. **可追溯**：所有操作都有 CR 记录，便于审计和回溯
4. **安全隔离**：管理集群使用独立的 namespace 和 RBAC 权限
5. **灰度升级**：支持控制面节点串行升级，降低风险


## 7. 功能性需求
1. **自助申请与审批**：Portal/API 支持租户提交集群规格（控制节点数、工作节点数、版本、网络/存储选项），可配置自动或人工审批。
2. **虚拟机生命周期管理**：支持 cluster-api 统一管理控制面/工作节点 VM，或调用 Terraform 模块创建所需基础设施，提供扩缩、重建、销毁能力。
3. **Ansible Playbook Kubernetes 安装**：提供标准化 Playbook，包含控制面部署、工作节点加入、CNI 插件、日志/监控/Ingress 组件安装及证书管理。
4. **状态监控与回调**：实时同步 CAPI、OpenStack、Ansible 状态，支持 Webhook/事件流推送租户或监控系统。
5. **配额与多租户隔离**：限制每租户集群数量、节点数量、CPU/Mem/网络资源；支持绑定命名空间或项目级权限。
6. **集群升级、扩缩、销毁**：通过声明式模板触发升级任务或节点增减，自动处理灰度策略与回滚；集群销毁自动回收所有资源。
7. **日志审计与报表**：记录所有操作、审批、失败原因，生成租户资源使用报表，为预算/计费提供基础。

## 8. 非功能性需求
- **升级与进化需求**：
  - cluster-api 控制器、Terraform 模块、Ansible Playbook 都需版本化管理，可灰度发布；提供回滚方案。
  - 支持 Kubernetes 版本升级（含组件替换）与 Playbook 变量扩展，保证向后兼容。
- **能力需求**：
  - 平台需支撑 10 租户、10,000 VM、500 集群同时在线，调度队列需支持 ≥200 并发任务，API QPS 300。
  - 任务执行应具备幂等性，可在失败后自动重试最多 N 次。
- **高可用需求**：
  - cluster-api 管理集群以多副本运行，并对管理集群自身进行备份；Terraform/Ansible 执行器使用多实例 + 队列调度。
  - OpenStack API 调用需具备重试和熔断机制，关键组件接入平台监控/告警。
- **接口需求**：
  - 提供 RESTful/OpenAPI 规范的接口，用于集群 CRUD、状态查询、配额管理。
  - 提供 Webhook/事件总线推送集群状态变更；支持与企业统一认证（OIDC/LDAP）和审计系统集成。

## 9. 产品边界与限制
- **功能边界**：
  - 仅支持基于 EOS/OpenStack 环境的虚拟机创建，其他 IaaS 不在范围。
  - 集群安装流程固定为平台提供的 Ansible Playbook，暂不支持租户自定义脚本或第三方安装器。
  - 集群内部应用部署、CI/CD、配置管理由上层 PaaS 负责，本产品仅覆盖基础集群生命周期。
  - 不含计费系统实现，仅输出资源使用报表供外部系统消费。
- **容量边界**：
  - 默认全局上限 10,000 VM、500 集群，若需突破需评估 EOS、OpenStack 及存储/网络容量。
  - 单租户默认最大集群数 50、控制面节点 9、工作节点 500，超额需审批。
  - Ansible Runner 并发任务初始限定 50，超过需扩容执行器资源或分片。
