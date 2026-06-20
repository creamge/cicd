# 本地自动化部署工具 — 设计规格

> 日期：2026-06-19
> 状态：已评审修订（v4）— 与实现计划双向同步：补 RunDetached、原子切换、nginx_reload_cmd、config.Duration、回滚取倒数第二条语义

## 1. 概述

### 1.1 目标

开发一个本地运行的自动化部署工具，实现从 GitHub 拉取代码 → 本地构建 → 传输到远程服务器 → 部署启动 → 健康检查的全流程自动化。

### 1.2 核心能力

- **GitHub 集成**：通过可配置的 Token、仓库地址、分支拉取项目
- **多类型项目支持**：
  - 前端：Vue（静态产物 + Nginx 托管）
  - 后端 Java：JAR 直跑 / Docker 容器化
  - 后端 Python：Docker 容器化 / 直运行
- **远程服务器部署**：通过 SSH 连接远程服务器执行部署
- **配置驱动**：所有参数通过 YAML 配置，不改代码切换环境/项目
- **全流程自动化**：pull → build → transfer → deploy → health，一条命令完成

### 1.3 技术选型

| 维度 | 选择 | 理由 |
|------|------|------|
| 实现语言 | Go | 单二进制分发、低内存、强并发（I/O 编排场景）、生态齐全 |
| 配置格式 | YAML | 可读性好，支持注释，Go 生态 yaml.v3 成熟 |
| 触发方式 | CLI（第一版） | 架构上预留 Webhook / Web 面板扩展点，内核复用 |
| 传输方式 | SFTP over SSH | 与部署共用 SSH 配置，不额外开服务 |
| CLI 框架 | cobra | Go 生态最成熟的 CLI 框架 |
| Git 库 | go-git | 纯 Go 实现，不依赖系统 git |
| SSH 库 | x/crypto/ssh | 官方扩展库 |
| SFTP 库 | pkg/sftp | 基于 SSH 通道，主流选择 |

### 1.4 非目标（YAGNI）

- 不做 Web 管理面板（第一版）
- 不做 Webhook 自动触发（第一版）
- 不做自动回滚（提供手动回滚命令）
- 不做多服务器负载均衡/蓝绿部署
- 不做构建缓存分布式管理

### 1.5 运行前置条件

本工具是"编排器"，本身不含编译器/容器引擎，以下依赖须在**运行 deploy 二进制的机器**上预装：

| 依赖 | 何时需要 | 备注 |
|------|---------|------|
| Docker | 部署 Docker 类型项目（`mode: docker`） | 本地 `docker build` / `docker save` |
| JDK + Maven | 部署 Java 项目 | `build.command` 中的 `mvn` 依赖 |
| Node.js + npm | 部署 Vue 项目 | `build.command` 中的 `npm` 依赖 |
| Python 3 | 部署 `mode: raw` 的 Python 项目 | 仅当 `build.command` 需要 pip 时 |
| git（可选） | 启用 `git.use_system_git` 降级时 | 见 §5.1 go-git 局限说明 |

> 远程服务器侧：JAR/静态部署需对应运行时（JVM/Nginx）；Docker 部署需远端装有 Docker Engine，且对部署账号的 docker 权限有约束，详见 [§6 安全模型](#6-安全模型)。

---

## 2. 项目结构

```
cicd/
├── main.go                      # CLI 入口，子命令 dispatch
├── go.mod
├── config/
│   ├── config.go                # YAML 解析、校验、环境变量展开
│   └── types.go                 # 配置结构体定义
├── source/
│   └── git.go                   # GitHub 拉取（go-git）
├── builder/
│   └── builder.go               # 本地构建调度（调 mvn/npm/docker build）
├── transport/
│   └── sftp.go                  # SFTP 文件传输
├── deployer/
│   ├── deployer.go              # Deployer 接口定义 + 工厂函数
│   ├── vue_static.go            # Vue 静态部署
│   ├── java_jar.go              # Java JAR 直跑
│   ├── java_docker.go           # Java Docker 部署
│   ├── python_docker.go         # Python Docker 部署
│   └── python_raw.go            # Python 直运行
├── remote/
│   └── ssh.go                   # SSH 连接管理、远程命令执行
├── health/
│   └── check.go                 # HTTP/TCP 健康检查
├── deploy/
│   └── pipeline.go              # 编排：pull→build→transfer→deploy→health
├── examples/
│   └── deploy.yaml              # 示例配置
└── docs/
    ├── usage.md                 # 详细使用文档
    └── architecture.md          # 架构文档（含架构图）
```

### 结构原则

- **每个目录单一职责**，文件不超过 300 行
- `deploy/pipeline.go` 是编排核心，调用其他模块，本身不含具体逻辑
- `deployer/` 下每个文件实现 `Deployer` 接口的一种，互相独立可单独测试
- `remote/ssh.go` 封装 SSH 连接，被 `transport` 和 `deployer` 共用

---

## 3. 配置文件设计

### 3.1 结构概览

一个 `deploy.yaml` 管所有项目和环境。分三层：

- `github`：全局 GitHub 配置（token、默认分支）
- `servers`：服务器池，定义一次多项目复用
- `projects`：项目列表，每个项目指定源、服务器、构建、部署方式

### 3.2 完整示例

```yaml
# deploy.yaml

# GitHub 全局配置（可被项目级覆盖）
github:
  token: "${GITHUB_TOKEN}"          # 从环境变量读，不硬编码
  default_branch: "main"
  use_system_git: false             # 默认用 go-git；项目依赖 LFS/submodule 时设 true 降级调用系统 git（见 §5.1）

# 服务器池：定义一次，多个项目复用
servers:
  prod-server:
    host: "192.168.1.100"
    port: 22
    user: "deploy"
    ssh_key: "~/.ssh/id_rsa"        # 私钥路径（与 password 二选一）
    # password: "${PROD_SSH_PWD}"   # 或用密码
    work_dir: "/opt/apps"           # 远程工作目录

  staging-server:
    host: "staging.example.com"
    port: 22
    user: "deploy"
    ssh_key: "~/.ssh/id_rsa"
    work_dir: "/opt/apps"

# 项目列表
projects:
  # ─── Vue 前端 ───
  vue-admin:
    type: "vue"                      # → vue_static 部署器
    github:
      repo: "my-org/vue-admin"
      branch: "main"
    build:
      command: "npm install && npm run build"
      artifact_dir: "dist"           # 构建产物目录
    server: "prod-server"
    deploy:
      target_dir: "/usr/share/nginx/html/vue-admin"
      nginx_reload: true
    health_check:
      url: "http://192.168.1.100/vue-admin/"
      initial_delay: 2s
      interval: 2s
      timeout: 30s

  # ─── Java JAR 直跑 ───
  java-api-jar:
    type: "java"
    github:
      repo: "my-org/java-api"
      branch: "main"
    build:
      command: "mvn clean package -DskipTests"
      artifact_file: "target/api.jar"
    server: "prod-server"
    deploy:
      mode: "jar"                    # jar | docker
      target_dir: "/opt/apps/java-api"
      start_cmd: "nohup java -jar api.jar --spring.profiles.active=prod &"
      stop_cmd: "pkill -f 'api.jar'"
    health_check:
      url: "http://192.168.1.100:8080/actuator/health"
      initial_delay: 15s     # 等待 Spring Boot 启动
      interval: 3s
      timeout: 90s

  # ─── Java Docker ───
  java-api-docker:
    type: "java"
    github:
      repo: "my-org/java-api"
      branch: "develop"
    build:
      command: "mvn clean package -DskipTests"
      artifact_file: "target/api.jar"
      dockerfile: "Dockerfile"
      image_name: "java-api:latest"
    server: "staging-server"
    deploy:
      mode: "docker"
      container_name: "java-api"
      ports: ["8080:8080"]
      env: ["SPRING_PROFILES_ACTIVE=staging"]
    health_check:
      url: "http://staging.example.com:8080/actuator/health"
      initial_delay: 15s
      interval: 3s
      timeout: 90s

  # ─── Python Docker ───
  python-bot:
    type: "python"
    github:
      repo: "my-org/python-bot"
      branch: "main"
    build:
      dockerfile: "Dockerfile"
      image_name: "python-bot:latest"
    server: "prod-server"
    deploy:
      mode: "docker"
      container_name: "python-bot"
      ports: ["5000:5000"]
      env: ["PYTHON_ENV=production"]
    health_check:
      type: "tcp"
      url: "192.168.1.100:5000"
      initial_delay: 5s
      timeout: 30s

  # ─── Python 直运行 ───
  python-script:
    type: "python"
    github:
      repo: "my-org/python-script"
      branch: "main"
    build:
      command: "pip install -r requirements.txt"
    server: "prod-server"
    deploy:
      mode: "raw"
      target_dir: "/opt/apps/python-script"
      start_cmd: "nohup python main.py &"
      stop_cmd: "pkill -f 'python main.py'"
```

### 3.3 配置规则

- **`${VAR}` 语法**：配置中使用环境变量占位，工具启动时展开。未设置的变量 → 启动报错，不静默用空值
- **服务器池**：`servers` 定义一次，项目通过 `server: <name>` 引用
- **项目级覆盖**：每个项目的 `github` 字段可覆盖全局配置（含 `token`、`default_branch`、`use_system_git`）
- **type + deploy.mode 组合**：
  - `type: vue` → 无 mode，固定静态部署
  - `type: java` + `mode: jar` → JAR 直跑
  - `type: java` + `mode: docker` → Docker 部署
  - `type: python` + `mode: docker` → Docker 部署
  - `type: python` + `mode: raw` → 直运行
- **build 字段**：
  - 非 Docker 类型：`build.command` 必填（本地 shell 命令，如 `npm run build`、`pip install -r requirements.txt`）
  - Docker 类型：`build.command` 可选；必填 `dockerfile` + `image_name`。默认直接 `docker build`；若镜像构建前需预处理（如先 `mvn package` 产出 jar 供 Dockerfile COPY），则在 `command` 中写明，构建器会先执行 `command` 再 `docker build`
  - **执行模型**：`build.command` 通过系统 shell 执行——Unix 系 `sh -c "<command>"`，Windows 系 `cmd /c "<command>"`——因此支持 `&&`、管道、重定向等 shell 语法。命令的当前工作目录为项目源码根目录
- **deploy 字段**：`mode`（jar/docker/raw）、`target_dir`、`start_cmd`/`stop_cmd`（jar/raw，由工具经 `RunDetached` 后台化执行，见 §5.2）、`container_name`/`ports`/`env`（docker）、`nginx_reload` + 可选 `nginx_reload_cmd`（vue，默认 `nginx -s reload`，常需 sudo，见 §6.2）
- **health_check 可选**：不配则跳过健康检查

### 3.4 配置校验

启动时校验，错误即 fatal：
- 必填字段缺失（repo、server、type 等）
- 服务器引用不存在（`server: xxx` 但 servers 里没有 xxx）
- type/mode 组合非法（如 `type: vue` + `mode: docker`）
- `${VAR}` 引用的环境变量未设置
- Docker 类型缺失 `dockerfile` 或 `image_name`

---

## 4. 部署流程编排

### 4.1 流程总览

```
deploy --project vue-admin
        │
        ▼
┌───────────────────────────────────────────────┐
│  1. 加载配置，校验，解析项目 + 服务器          │
│  2. 创建/复用本地缓存目录                      │
│  3. 按阶段顺序执行（受 --skip / --only 控制）   │
└───────────────────────────────────────────────┘
        │
        ▼
   ┌─────────┐     ┌─────────┐     ┌───────────┐     ┌─────────┐     ┌─────────┐
   │  Pull   │ ──▶ │  Build  │ ──▶ │ Transfer  │ ──▶ │ Deploy  │ ──▶ │ Health  │
   │ git     │     │ mvn/npm │     │ SFTP/     │     │ SSH     │     │ HTTP    │
   │ clone   │     │ docker  │     │ docker    │     │ 远端命令 │     │ 探测    │
   └─────────┘     └─────────┘     └───────────┘     └─────────┘     └─────────┘
```

每个阶段：成功打 ✓ + 耗时，失败打 ✗ + 错误详情，立即终止后续阶段。

**阶段控制语义**（`--skip-*` 与 `--only` 的合并规则）：

- `--only` 为正序白名单：仅执行列出的阶段（如 `--only transfer,deploy`），优先级最高
- 未指定 `--only` 时，`--skip-pull` / `--skip-build` / `--skip-transfer` / `--skip-deploy` / `--skip-health` 各自从全流程中剔除对应阶段，可组合使用（如 `--skip-pull --skip-health`）
- `--only` 与 `--skip-*` 同时出现：`--only` 生效，`--skip-*` 被忽略并打印 warning（避免相互矛盾）
- `--dry-run`：仅打印**将执行的命令与传输目标**，不真正执行任何写操作（不 clone/fetch、不 build、不传输、不 deploy），用于校验配置与预演；与 `--rollback` 互斥

### 4.2 核心数据结构

```go
// 部署阶段
type Phase string
const (
    PhasePull     Phase = "pull"
    PhaseBuild    Phase = "build"
    PhaseTransfer Phase = "transfer"
    PhaseDeploy   Phase = "deploy"
    PhaseHealth   Phase = "health"
)

// 部署上下文，贯穿全流程
type DeployContext struct {
    Project    config.Project
    Server     config.Server
    WorkDir    string          // 本地临时工作目录
    Artifact   string          // 构建产物路径
    Log        *StepLogger     // 带颜色/时间戳的日志
    StartTime  time.Time
}

// 部署选项（来自 CLI 参数）
type Options struct {
    Project        string
    ConfigPath     string         // --config
    DryRun         bool
    SkipPhases     []Phase        // --skip-pull / --skip-build / --skip-transfer / --skip-deploy / --skip-health
    OnlyPhases     []Phase        // --only 指定的阶段（优先级最高）
    Rollback       bool           // --rollback
    RollbackTarget string         // --to <commit|index>，空则回滚到上一成功记录
}
```

### 4.3 Deployer 接口

每种项目类型实现此接口，主程序按 type+mode 分发：

```go
type Deployer interface {
    // 本地构建：调 mvn/npm/docker build
    Build(ctx context.Context, dc *DeployContext) error

    // 传输：JAR/静态文件走 SFTP，Docker 走 save|load
    Transfer(ctx context.Context, dc *DeployContext, ssh *remote.SSHClient) error

    // 远端部署：SSH 执行启动/重启命令
    Deploy(ctx context.Context, dc *DeployContext, ssh *remote.SSHClient) error
}
```

### 4.4 类型分发矩阵

| type | mode | 实现文件 | 构建产物 | 传输方式 | 远端部署 |
|------|------|---------|---------|---------|---------|
| vue | — | vue_static.go | `dist/` 目录 | SFTP 传目录 | 复制到 nginx 目录，reload |
| java | jar | java_jar.go | `target/xxx.jar` | SFTP 传文件 | stop旧 → 传jar → start |
| java | docker | java_docker.go | jar + Dockerfile → 镜像 | `docker save \| ssh docker load` | stop旧容器 → run新容器 |
| python | docker | python_docker.go | 代码 + Dockerfile → 镜像 | `docker save \| ssh docker load` | stop旧容器 → run新容器 |
| python | raw | python_raw.go | 代码目录 | SFTP 传目录 | stop旧 → start |

### 4.5 日志格式

```
[22:30:01] [vue-admin] ✓ Pull      3.2s   cloned my-org/vue-admin@main
[22:30:04] [vue-admin] ✓ Build     45.1s  npm run build → dist/ (12 files)
[22:30:05] [vue-admin] ✓ Transfer   2.1s  8.3 MB → prod-server
[22:30:07] [vue-admin] ✓ Deploy     1.8s  nginx reloaded
[22:30:08] [vue-admin] ✓ Health     0.3s  GET / → 200
[22:30:08] [vue-admin] ✓ Done       52.5s
```

失败时：
```
[22:31:15] [java-api] ✓ Pull      3.2s
[22:31:18] [java-api] ✗ Build     FAILED  exit code 1
                           mvn clean package -DskipTests
                           [ERROR] COMPILATION ERROR
                           [ERROR] src/main/App.java:[10] cannot find symbol
                           ...
[22:31:18] [java-api] ✗ Aborted   build phase failed, subsequent phases skipped
```

---

## 5. 关键实现细节

### 5.1 Git 拉取（source/git.go）

使用 `go-git` 库（纯 Go，不依赖系统 git）：
- 首次：`git clone` 到 `~/.deploy-cache/<project>/`
- 后续：`git fetch` + `git checkout <branch>` + `git reset --hard origin/<branch>` + **`git clean -fdx`**（清除 untracked 残留，防止上次构建产物污染本次部署）
- **Token 认证**：通过 go-git 的 `http.BasicAuth`（`Username: "x-access-token"`、`Password: token`）传入，**绝不拼接到 URL**。原因：URL 形式的 token 会在认证失败/网络错误时被 go-git 回显到 stderr，造成泄露
- **日志脱敏**：所有日志/错误中仓库地址一律打印为 `github.com/<repo>`（去 scheme 与 token），不出现完整 URL
- 缓存目录复用，避免每次全量 clone

> go-git 局限：对 Git LFS、submodule、超大仓库支持与性能弱于原生 git。若项目依赖 LFS/submodule，在配置中预留 `git.use_system_git: true` 开关降级调用系统 git（此时宿主需预装 git，见 §1.5）。

### 5.2 SSH 连接管理（remote/ssh.go）

```go
type SSHClient struct {
    client *ssh.Client
}

func NewClient(server config.Server) (*SSHClient, error)
func (c *SSHClient) Run(cmd string) (string, error)                  // 前台命令，等待结束
func (c *SSHClient) RunDetached(cmd, logPath string) (string, error) // 后台命令，重定向三端后立即返回
func (c *SSHClient) Close() error
```

- 优先私钥认证（`ssh_key`），其次密码认证（`password`）
- 一个部署任务一个连接，用完即关
- 私钥路径支持 `~` 展开
- **后台命令必须走 `RunDetached`**：`start_cmd`/`stop_cmd` 等后台进程经它执行——内部以 `nohup sh -c '<cmd>' </dev/null >><log> 2>&1 &` 重定向三端并脱离会话。若用 `Run()`，后台进程会持有 stdio pipe 导致会话永久阻塞

### 5.3 SFTP 传输（transport/sftp.go）

```go
func UploadDir(ssh *remote.SSHClient, localDir, remoteDir string) error
func UploadFile(ssh *remote.SSHClient, localPath, remotePath string) error
```

- 用 `pkg/sftp` 库（基于 SSH 通道）
- 传目录时递归，保持目录结构
- 传前先在远端 `mkdir -p` 确保目录存在
- **原子部署**：静态目录类传输先上传到 `<target>.new` 暂存目录，部署阶段再 `mv` 旧目录为 `.bak`、`mv .new → target` 完成原子切换（同分区 mv 原子），避免传输中途失败留下"半新半旧"

### 5.4 Docker 镜像传输

不走 SFTP，走 docker 原生管道：
```bash
# 本地构建
docker build -t <image_name> -f <dockerfile> <context>

# 传输（流式，不落临时文件）
docker save <image> | gzip | ssh deploy@server "gunzip | docker load"

# 远端部署
docker stop <container> 2>/dev/null; docker rm <container> 2>/dev/null
docker run -d --name <container> -p <ports> -e <env> <image>
```

实现约束：
- **进度回显**：`docker save` 输出接进度计数器，每传输约 5% 打印一次已发送字节，避免大镜像（数百 MB~GB）时长时间无反馈
- **完整性校验**：传输完成后远端执行 `docker image inspect <image>` 确认 load 成功；失败则判定 transfer 阶段失败，不进入 deploy
- **失败定位**：管道任一段中断（本地 save / 网络 / 远端 load）统一上报"transfer failed"，并通过 SSH 退出码区分中断发生在本地还是远端
- **大镜像建议**：超 1 GB 或弱网环境建议改用镜像仓库（registry）推/拉而非流式管道；第一版支持流式，registry 列为未来扩展

### 5.5 健康检查（health/check.go）

```go
type HealthConfig struct {
    Type         string        // "http"（默认）| "tcp"
    URL          string        // http 模式为完整 URL；tcp 模式为 host:port
    InitialDelay time.Duration // 启动后等待多久开始探测（grace），默认 0
    Interval     time.Duration // 探测间隔，默认 2s
    Timeout      time.Duration // 总超时（含 initial_delay），默认 30s
    Retries      int           // 最大重试次数；0 表示仅用 timeout 兜底
}

func Check(ctx context.Context, cfg HealthConfig) error
```

- 先等 `initial_delay`（解决 Java 等慢启动服务一上来就探测必失败的问题）
- 之后按 `interval` 轮询：HTTP 模式 2xx/3xx 视为成功；TCP 模式连接建立即成功
- `retries` 与 `timeout` 取先到者；超限返回 error
- 不配 `health_check` 则跳过
- **Duration 字段类型**：`initial_delay`/`interval`/`timeout` 在 Go 侧用自定义 `config.Duration`（实现 `UnmarshalYAML`），故配置可直接写 `30s`/`2m`/`1h`，内部转 `time.Duration` 使用
- **Vue 静态项目建议**：多个 vue 项目共用同一 nginx 时，`url` 应指向项目自身路径（如 `http://host/vue-admin/index.html`）或独有资源，避免共用根路径无法区分单个项目健康度

### 5.6 CLI 命令

```bash
deploy list                                    # 列出所有注册项目
deploy --project <name>                        # 部署单个项目
deploy --project <a>,<b>                       # 批量部署（顺序执行）
deploy --project <name> --dry-run              # 预览不执行
deploy --project <name> --skip-build           # 跳过构建（也可 --skip-pull/transfer/deploy/health）
deploy --project <name> --skip-pull --skip-health  # 组合跳过多阶段
deploy --project <name> --only transfer,deploy # 只跑指定阶段
deploy --project <name> --rollback             # 回滚到上一版本
deploy --project <name> --rollback --to a1b2c3d  # 回滚到指定 commit
deploy --config <path>                         # 指定配置文件（默认 ./deploy.yaml）
```

---

## 6. 安全模型

部署工具持有生产服务器的 SSH 凭据与 GitHub Token，属高价值攻击面。以下为强制约束。

### 6.1 凭据管理

- **不硬编码**：Token、SSH 密码等敏感值一律走 `${VAR}` 环境变量展开（见 §3.3），未设置即 fatal
- **优先私钥认证**：SSH 默认用 `ssh_key`；`password` 认证仅作兜底，启动时打印 warning
- **缓存不含密**：`~/.deploy-cache` 与 `history.jsonl`（见 §7.2）不写入任何凭据；`deploy.yaml` 若含 `${VAR}` 以外的敏感字面量，文档提醒设置 `chmod 600`
- **Token 日志脱敏**：见 §5.1，仓库地址打印脱敏形式，禁止回显 token

### 6.2 远端 Docker 权限约束（重要）

`docker save | ssh … docker load` 与 `docker run` 要求远端 SSH 用户可调用 docker。**`docker` 组等价于 root**（可通过 `docker run -v /:/host` 读写宿主根分区提权）。因此：

- **首选**：远端使用 rootless docker，或为部署用户配置 docker socket 的受限访问
- **次选**：专建部署用户，经 sudoers 白名单限定仅允许 `docker stop/rm/run/load/inspect`
- **禁止**：将通用运维账号直接加入 `docker` 组用于自动化部署
- `docs/usage.md` 须提供远端权限加固示例，作为 Docker 类型部署的前置 checklist

### 6.3 命令执行边界

- `start_cmd` / `stop_cmd` / `build.command` 属**可信配置**（由部署管理员编写），工具仍应：剔除含控制字符的配置值；执行前在日志打印完整命令（脱敏后）便于审计
- SSH 远端命令一律非交互执行，不依赖远端 shell 的 alias / rc 注入

---

## 7. 错误处理与回滚

### 7.1 错误处理分层

| 层级 | 策略 |
|------|------|
| 配置错误（缺字段、引用不存在） | 启动即 fatal，列出具体问题 |
| 环境错误（无 JDK、无 Docker、SSH 连不上） | 对应阶段失败，提示缺什么 |
| 构建错误（mvn/npm 失败） | 捕获 exit code + stderr，打印后终止 |
| 传输错误（SFTP 中断） | 终止，提示"远端文件可能不完整" |
| 部署错误（远端命令失败） | 打印远端 stderr，终止，不自动回滚 |
| 健康检查失败 | 报警但不自动回滚，提示可手动回滚 |

### 7.2 部署历史与手动回滚

每次成功部署后，向 `~/.deploy-cache/<project>/history.jsonl` 追加一条记录（JSON Lines，便于追加与解析）：

```json
{"time":"2026-06-19T22:30:08+08:00","commit":"a1b2c3d","image":"sha256:...","artifact":"api.jar","status":"success","deployer":"java_docker"}
```

字段：`time`（部署时间）、`commit`（git commit sha）、`image`/`artifact`（镜像 ID 或产物名）、`status`、`deployer` 类型。该文件同时充当**部署审计日志**（何时、哪个 commit、部署了什么）。

各类型记录规则：

| deployer 类型 | image 字段 | artifact 字段 |
|--------------|-----------|--------------|
| `java_docker` / `python_docker` | 镜像 sha256 ID | 空 |
| `java_jar` | 空 | jar 文件名（如 `api.jar`） |
| `vue_static` | 空 | 产物目录名（如 `dist`） |
| `python_raw` | 空 | 产物目录名（如 `python-script`） |

回滚机制：

- **`deploy --project <name> --rollback`**：默认回滚到上一版本，即 `history.jsonl` 倒数第二条记录（最新一条是当前线上版本）；JAR/静态回滚分步执行（stop → 恢复 `.bak` → start），避免单条命令链拼接出错
- **`--rollback --to <commit|index>`**：回滚到指定历史版本（按 commit sha 或历史序号）
- Docker：按记录的 `image` 重新 `docker run`（旧镜像须仍在远端，否则提示需重新传输）
- JAR：部署前备份旧 jar 为 `xxx.jar.bak.<timestamp>`；回滚时按历史记录恢复对应版本并重启
- 静态：部署前备份旧目录为 `target_dir.bak.<timestamp>`；回滚同理
- **保留策略**：默认保留最近 10 个备份与 history 记录，超出自动清理最旧，避免磁盘膨胀

> 若需记录"谁"触发部署，可在配置中预留 `notify` 钩子（第一版不实现）写入触发者。

---

## 8. 依赖清单

| 库 | 用途 |
|---|---|
| `gopkg.in/yaml.v3` | YAML 配置解析 |
| `github.com/go-git/go-git/v5` | Git 操作 |
| `golang.org/x/crypto/ssh` | SSH 连接 |
| `github.com/pkg/sftp` | SFTP 文件传输 |
| `github.com/spf13/cobra` | CLI 框架 |
| `github.com/fatih/color` | 彩色日志输出 |

---

## 9. 测试策略

| 模块 | 测试方式 |
|------|---------|
| `config/` | 单元测试：YAML 解析、缺字段校验、环境变量展开 |
| `deployer/` | 接口 mock SSHClient，测试每个类型的 Build/Transfer/Deploy |
| `health/` | 用 `httptest` 起本地 server 测试轮询逻辑 |
| `deploy/pipeline.go` | mock 各阶段，测试编排顺序、skip/only 优先级（见 §4.1）、错误终止 |
| 集成测试 | 用 [testcontainers](https://golang.testcontainers.org/) 起带 sshd 的容器做真实 SFTP / docker load 集成验证，纳入 CI |

---

## 10. 交付物

开发完成后交付：

1. **可执行二进制** `deploy`（单文件，跨平台编译）
2. **`README.md`** — 快速上手（安装、**运行前置条件**见 §1.5、配置、部署命令）
3. **`docs/usage.md`** — 详细使用文档：
   - 配置字段全说明
   - 各项目类型完整配置示例
   - CLI 参数全解
   - **远端权限加固 checklist**（docker 组提权规避，见 §6.2）
   - 故障排查 FAQ
4. **`docs/architecture.md`** — 架构文档：
   - 整体架构图（Mermaid 格式，GitHub 可渲染）
   - 模块职责说明
   - 部署流程图
   - 数据流图
5. **`examples/deploy.yaml`** — 示例配置（可直接复制修改使用）

---

## 11. 架构图

```mermaid
graph TB
    subgraph CLI["CLI 入口层 (main.go + cobra)"]
        CMD["deploy --project xxx<br/>--skip-build / --dry-run / --rollback"]
    end

    subgraph CONFIG["配置层 (config/)"]
        YAML["deploy.yaml"]
        PARSE["解析 + 校验 + 环境变量展开"]
    end

    subgraph CORE["部署内核 (deploy/pipeline.go)"]
        ORCH["编排器 Run<br/>pull→build→transfer→deploy→health"]
    end

    subgraph PHASES["部署阶段"]
        P1["1. Pull<br/>source/git.go<br/>go-git"]
        P2["2. Build<br/>builder/builder.go<br/>mvn/npm/docker"]
        P3["3. Transfer<br/>transport/sftp.go<br/>pkg/sftp"]
        P4["4. Deploy<br/>deployer/*.go"]
        P5["5. Health<br/>health/check.go<br/>HTTP/TCP 探测"]
    end

    subgraph DEPLOYERS["Deployer 实现 (deployer/)"]
        FACTORY["工厂: 按 type+mode 分发"]
        D1["vue_static<br/>Vue→Nginx"]
        D2["java_jar<br/>JAR 直跑"]
        D3["java_docker<br/>Java→Docker"]
        D4["python_docker<br/>Python→Docker"]
        D5["python_raw<br/>Python 直运行"]
    end

    subgraph REMOTE["远程服务器"]
        SSH["SSH/SFTP 通道"]
        DOCKER["Docker Engine"]
        NGINX["Nginx"]
        JVM["JVM 进程"]
    end

    CMD --> YAML
    YAML --> PARSE
    PARSE --> ORCH
    ORCH --> P1 --> P2 --> P3 --> P4 --> P5
    P4 --> FACTORY
    FACTORY --> D1 & D2 & D3 & D4 & D5
    D1 --> SSH --> NGINX
    D2 --> SSH --> JVM
    D3 --> SSH --> DOCKER
    D4 --> SSH --> DOCKER
    D5 --> SSH --> JVM
    P3 --> SSH
```

### 部署流程时序

```mermaid
sequenceDiagram
    participant U as 用户
    participant CLI as deploy CLI
    participant G as GitHub
    participant L as 本地构建
    participant S as 远程服务器

    U->>CLI: deploy --project vue-admin
    CLI->>CLI: 加载 deploy.yaml，校验配置
    CLI->>G: git clone / fetch (token 认证)
    G-->>CLI: 代码拉取到本地缓存
    CLI->>L: 执行 build.command (npm/mvn/docker)
    L-->>CLI: 构建产物 (dist/jar/image)
    CLI->>S: SFTP 传输 / docker save|load
    S-->>CLI: 传输完成
    CLI->>S: SSH 执行部署命令
    S-->>CLI: 服务启动
    CLI->>S: HTTP 健康检查 (可选)
    S-->>CLI: 200 OK
    CLI-->>U: ✓ 部署成功 + 耗时统计
```
