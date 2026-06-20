# deploy — 本地自动化部署工具

从 GitHub 拉取代码 → 本地构建 → 传输到远程服务器 → 部署 → 健康检查，一条命令完成。

## 快速开始

### 1. 安装

```bash
go build -o deploy .
```

### 2. 运行前置条件

本工具是"编排器"，本身不含编译器/容器引擎。根据你的项目类型，在**运行 deploy 的机器**上预装：

| 依赖 | 何时需要 |
|------|---------|
| Docker | 部署 `mode: docker` 的项目 |
| JDK + Maven | 部署 Java 项目 |
| Node.js + npm | 部署 Vue 项目 |
| Python 3 | 部署 `mode: raw` 的 Python 项目 |

远程服务器侧：
- JAR/静态部署需对应运行时（JVM/Nginx）
- Docker 部署需远端装有 Docker Engine（见 [安全模型](docs/usage.md#远端-docker-权限加固)）

### 3. 配置

```bash
cp examples/deploy.yaml ./deploy.yaml
# 编辑 deploy.yaml，填入你的项目信息
export GITHUB_TOKEN="ghp_xxxx"
```

### 4. 部署

```bash
./deploy list                         # 查看所有项目
./deploy --project vue-admin          # 部署单个项目
./deploy --project vue-admin --dry-run # 预览不执行
```

详细文档见 [docs/usage.md](docs/usage.md)。
