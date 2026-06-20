# 架构文档

## 整体架构图

```mermaid
graph TB
    subgraph CLI["CLI 入口层 (main.go + cobra)"]
        CMD["deploy --project xxx<br/>--skip / --dry-run / --rollback"]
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
        P3["3. Transfer<br/>transport/sftp.go + docker.go"]
        P4["4. Deploy<br/>deployer/*.go"]
        P5["5. Health<br/>health/check.go"]
    end

    subgraph DEPLOYERS["Deployer 实现 (deployer/)"]
        FACTORY["工厂: 按 type+mode 分发"]
        D1["vue_static"]
        D2["java_jar"]
        D3["java_docker"]
        D4["python_docker"]
        D5["python_raw"]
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
```

## 模块职责

| 模块 | 职责 |
|------|------|
| `config/` | YAML 解析、环境变量展开、配置校验 |
| `core/` | 共享类型（Phase/DeployContext/Options/StepLogger），打破循环依赖 |
| `source/` | go-git 拉取代码，缓存复用 |
| `builder/` | 本地构建命令执行（sh -c / cmd /c） |
| `remote/` | SSH 连接管理、命令执行（含 RunDetached 后台执行） |
| `transport/` | SFTP 文件传输 + Docker save\|load 管道 |
| `deployer/` | 5 种 Deployer 实现 + 工厂 + 历史记录 + 回滚 |
| `health/` | HTTP/TCP 健康检查 |
| `deploy/` | 编排器，串联全流程 |
| `cli/` | cobra 命令定义 |

## 包依赖关系

```
cli → deploy → deployer → core
              deploy → core
              deploy → config / source / builder / transport / remote / health
              deployer → config / builder / transport / remote / core
```

`core` 包不含业务逻辑，仅定义共享类型，确保 `deploy`（编排器）与 `deployer`（部署器实现）之间无循环依赖。

## 部署流程时序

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

## 数据流

1. **配置流**：`deploy.yaml` → `config.Load()` → `Config` 结构体（含环境变量展开）
2. **代码流**：`GitHub` → `source.Pull()` → `~/.deploy-cache/<project>/`
3. **构建流**：`~/.deploy-cache/<project>/` → `builder.Run()` → 产物（dist/jar/image）
4. **传输流**：本地产物 → `transport.Upload*()` 或 `transport.DockerTransfer()` → 远端服务器
5. **部署流**：远端 SSH 命令 → 服务启动
6. **健康流**：`health.Check()` → HTTP/TCP 探测 → 成功/失败
7. **审计流**：成功部署 → `deployer.AppendHistory()` → `~/.deploy-cache/<project>/history.jsonl`

## Deployer 分发矩阵

| type | mode | 实现文件 | 构建产物 | 传输方式 | 远端部署 |
|------|------|---------|---------|---------|---------|
| vue | — | vue_static.go | `dist/` 目录 | SFTP 传到 staging 目录 | 原子切换 mv + nginx reload |
| java | jar | java_jar.go | `target/xxx.jar` | SFTP 传文件 | 备份旧 jar + stop + RunDetached start |
| java | docker | java_docker.go | jar + Dockerfile → 镜像 | `docker save \| ssh docker load` | stop+rm 旧容器 → run 新容器 |
| python | docker | python_docker.go | 代码 + Dockerfile → 镜像 | `docker save \| ssh docker load` | stop+rm 旧容器 → run 新容器 |
| python | raw | python_raw.go | 代码目录 | SFTP 传目录 | stop + RunDetached start |

## 错误处理分层

| 层级 | 策略 |
|------|------|
| 配置错误（缺字段、引用不存在） | 启动即 fatal |
| 环境错误（无 JDK/Docker、SSH 连不上） | 对应阶段失败终止 |
| 构建错误（mvn/npm 失败） | 捕获 exit code + stderr 终止 |
| 传输错误（SFTP 中断） | 终止，提示远端文件可能不完整 |
| 部署错误（远端命令失败） | 打印远端 stderr 终止，不回滚 |
| 健康检查失败 | 报警不自动回滚，提示可手动回滚 |
