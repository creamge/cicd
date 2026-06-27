# 使用文档

## 配置字段全说明

### 顶层结构

| 字段 | 说明 |
|------|------|
| `github` | 全局 GitHub 配置 |
| `servers` | 服务器池 |
| `projects` | 项目列表 |

### github

| 字段             | 类型     | 必填  | 说明                                                                      |
|----------------|--------|-----|-------------------------------------------------------------------------|
| token          | string | 视情况 | GitHub Token，用 `${VAR}` 引用环境变量。使用 GitHub 源时必填；使用本地项目（见 `local_path`）可不填 |
| default_branch | string | 否   | 默认分支，默认 `main`                                                          |
| use_system_git | bool   | 否   | 设 true 降级用系统 git（LFS/submodule 项目）                                      |

### servers

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| host | string | 是 | 服务器地址 |
| port | int | 否 | SSH 端口，默认 22 |
| user | string | 是 | SSH 用户 |
| ssh_key | string | 否 | 私钥路径（与 password 二选一） |
| password | string | 否 | SSH 密码（用 `${VAR}`） |
| work_dir | string | 否 | 远程工作目录 |

### projects

每个项目**必须指定一种源码来源**：`github.*`（远程）或 `local_path`（本地），二选一。

| 字段                                | 类型       | 必填          | 说明                                                                         |
|-----------------------------------|----------|-------------|----------------------------------------------------------------------------|
| type                              | string   | 是           | `vue` / `java` / `python`                                                  |
| local_path                        | string   | 视情况         | **本地项目路径**（与 `github.*` 二选一）。填写后跳过 git clone，直接使用本地目录作为源码。需是本地已存在的目录       |
| github.repo                       | string   | 视情况         | 仓库地址（如 `my-org/repo`）。与 `local_path` 二选一                                   |
| github.branch                     | string   | 否           | 分支，默认用全局                                                                   |
| build.command                     | string   | 视情况         | 非 Docker 必填；Docker 可选。工作目录为项目源码根目录（GitHub 项目为 clone 缓存，本地项目为 `local_path`） |
| build.artifact_dir                | string   | vue         | 构建产物目录                                                                     |
| build.artifact_file               | string   | java jar    | 构建产物文件                                                                     |
| build.dockerfile                  | string   | docker      | Dockerfile 路径                                                              |
| build.image_name                  | string   | docker      | 镜像名                                                                        |
| server                            | string   | 是           | 引用 servers 中的名称                                                            |
| deploy.mode                       | string   | java/python | `jar`/`docker`/`raw`                                                       |
| deploy.target_dir                 | string   | jar/raw/vue | 部署目标目录                                                                     |
| deploy.start_cmd                  | string   | jar/raw     | 启动命令                                                                       |
| deploy.stop_cmd                   | string   | jar/raw     | 停止命令                                                                       |
| deploy.container_name             | string   | docker      | 容器名                                                                        |
| deploy.ports                      | []string | docker      | 端口映射                                                                       |
| deploy.env                        | []string | docker      | 环境变量                                                                       |
| deploy.nginx_reload               | bool     | vue         | 是否 reload nginx                                                            |
| deploy.nginx_reload_cmd           | string   | vue         | 自定义 reload 命令（默认 `nginx -s reload`，常需 sudo）                                |
| deploy.reverse_proxy              | object   | 否           | **Nginx / Caddy 反向代理或静态站点自动配置**（见下方说明）                                     |
| deploy.reverse_proxy.type         | string   | 是           | `nginx` 或 `caddy`                                                          |
| deploy.reverse_proxy.domain       | string   | 是           | 域名（如 `api.example.com`）                                                    |
| deploy.reverse_proxy.backend_port | int      | 视情况         | **后端反向代理**时填端口（如 `8080`）；**静态站点**时省略或设为 0                                  |
| deploy.reverse_proxy.config_dir   | string   | 否           | 自定义远端配置目录（覆盖 Nginx 自动探测 / Caddy 默认路径）                                      |
| deploy.reverse_proxy.required     | bool     | 否           | proxy 配置失败是否终止部署（默认 `true`；设 `false` 仅警告继续）                                |
| health_check                      | object   | 否           | 健康检查配置                                                                     |

### health_check

| 字段 | 类型 | 默认 | 说明 |
|------|------|------|------|
| type | string | `http` | `http` 或 `tcp` |
| url | string | — | http: 完整 URL；tcp: host:port |
| initial_delay | duration | 0 | 启动后等待时间 |
| interval | duration | 2s | 探测间隔 |
| timeout | duration | 30s | 总超时 |
| retries | int | 0 | 最大重试次数 |

## CLI 参数全解

```bash
deploy list                                    # 列出所有项目
deploy --project <name>                        # 部署单个项目
deploy --project <a>,<b>                       # 批量部署
deploy --project <name> --dry-run              # 预览不执行
deploy --project <name> --skip pull            # 跳过 pull 阶段
deploy --project <name> --skip pull --skip health  # 跳过多阶段
deploy --project <name> --only transfer,deploy # 只执行指定阶段
deploy --project <name> --rollback             # 回滚到上一版本
deploy --project <name> --rollback --to a1b2c3d  # 回滚到指定 commit
deploy --config <path>                         # 指定配置文件
```

## 本地项目

### 适用场景

你已有本地代码仓库，不想经过 GitHub pull 流程，直接构建并部署到远程服务器。

### 配置方式

在 `projects` 下用 `local_path` 替代 `github.*`：

```yaml
projects:
  my-local-app:
    type: "vue"
    local_path: "/home/user/projects/my-app"   # 本地代码目录
    build:
      command: "npm install && npm run build"
      artifact_dir: "dist"
    server: "prod-server"
    deploy:
      target_dir: "/usr/share/nginx/html/my-app"
      nginx_reload: true
```

### 与 GitHub 项目对比

| 方面           | GitHub 项目                            | 本地项目                 |
|--------------|--------------------------------------|----------------------|
| 源码来源         | `github.repo`                        | `local_path`         |
| Pull 阶段      | git clone/fetch 到 `~/.deploy-cache/` | 跳过，直接使用本地目录          |
| GitHub Token | 必须                                   | 不需要                  |
| Build 阶段     | 在 `~/.deploy-cache/<name>/` 下执行      | 在 `local_path` 下执行   |
| 后续阶段         | Transfer → Deploy → Health           | 完全相同                 |
| 回滚           | 支持（基于历史记录）                           | 支持（基于历史记录，commit 为空） |

### 注意事项

- `local_path` 必须是本地已存在的目录，启动时校验
- 构建命令（`build.command`）以 `local_path` 为工作目录执行
- 与 GitHub 项目可共存于同一配置文件
- `--skip pull` 对本地项目同样有效（会跳过路径校验，慎用）

## 反向代理 / 静态站点配置

部署后自动在远端服务器上生成 Nginx 或 Caddy 配置并 reload，无需手动登录服务器操作。

### 工作原理

部署流程中，Service 启动成功后，工具会：

1. **自动探测**远端 Nginx/Caddy 配置目录（或使用 `config_dir` 指定的路径）
2. 根据模板生成配置文件
3. 通过 SSH 写入远端服务器
4. （Nginx）执行 `nginx -t` 校验语法
5. 执行 reload 使配置生效

### Nginx 配置目录自动探测

不填 `config_dir` 时，工具会通过 `nginx -V` 自动探测：

1. 解析 `--conf-path` 找到主配置路径（如 `/etc/nginx/nginx.conf`）
2. 读取主配置中的 `include` 指令，识别配置片段目录模式：
   - **sites-enabled** 模式 → 写入 `sites-available/` + symlink 到 `sites-enabled/`
   - **conf.d** 模式 → 直接写入 `conf.d/`，不创建 symlink
3. 探测失败 → fallback 到标准路径 `sites-available` / `sites-enabled`

**Caddy 暂不支持自动探测**，默认写入 `/etc/caddy/conf.d/`。

### 手动指定目录

如果自动探测不准确，可用 `config_dir` 覆盖：

```yaml
deploy:
  reverse_proxy:
    type: "nginx"
    domain: "api.example.com"
    config_dir: "/usr/local/etc/nginx/conf.d"   # 自定义路径，不创建 symlink
```

### 后端项目（反向代理）

Java / Python 后端项目部署后监听某个端口（如 `8080`），通过 `reverse_proxy` 自动配置 Nginx / Caddy 反向代理：

```yaml
deploy:
  mode: "jar"
  start_cmd: "nohup java -jar api.jar &"
  reverse_proxy:
    type: "nginx"              # 或 "caddy"
    domain: "api.example.com"
    backend_port: 8080          # 后端监听端口
```

生成的 Nginx 配置：

```nginx
server {
    listen 80;
    server_name api.example.com;
    location / {
        proxy_pass http://localhost:8080;
    }
}
```

生成的 Caddy 配置（Caddy 自动管理 Let's Encrypt SSL 证书）：

```caddy
api.example.com {
    reverse_proxy localhost:8080
}
```

### 前端项目（静态站点）

Vue 静态项目通过 `reverse_proxy` 自动配置 Nginx / Caddy 提供静态文件服务：

```yaml
deploy:
  target_dir: "/usr/share/nginx/html/admin"
  reverse_proxy:
    type: "nginx"              # 或 "caddy"
    domain: "admin.example.com"
    # 不填 backend_port → 生成静态站点配置
```

生成的 Nginx 配置：

```nginx
server {
    listen 80;
    server_name admin.example.com;
    root /usr/share/nginx/html/admin;
    index index.html;
    location / {
        try_files $uri $uri/ /index.html;
    }
}
```

生成的 Caddy 配置：

```caddy
admin.example.com {
    root * /usr/share/nginx/html/admin
    try_files {path} /index.html
    file_server
}
```

### 远端前置条件

| 反向代理  | 远端需安装 | 配置文件路径                                                                           |
|-------|-------|----------------------------------------------------------------------------------|
| Nginx | nginx | 写入 `/etc/nginx/sites-available/<domain>.conf`，启用 symlink 到 `sites-enabled`       |
| Caddy | caddy | 写入 `/etc/caddy/conf.d/<domain>.conf`（主 Caddyfile 需 `import /etc/caddy/conf.d/*`） |

Caddy 配置片段方式需要主 Caddyfile 包含 import 指令：

```caddy
# /etc/caddy/Caddyfile
import /etc/caddy/conf.d/*
```

### 与 `nginx_reload` 的关系

- `nginx_reload` 仅执行 reload（假设配置已存在），适用于你手动管理 nginx 配置的场景
- `reverse_proxy` 会自动生成配置 + reload，适合不想手动登录服务器的场景
- 两者可同时使用，`reverse_proxy` 负责首次配置，`nginx_reload` 不影响

## build.command 执行模型

`build.command` 通过系统 shell 执行——Unix 系 `sh -c "<command>"`，Windows 系 `cmd /c "<command>"`——因此支持 `&&`、管道、重定向等 shell 语法。命令的当前工作目录为项目源码根目录。

## 远端 Docker 权限加固

`docker` 组等价于 root（可通过 `docker run -v /:/host` 提权）。部署用户权限加固：

### 首选：rootless docker

```bash
# 远端服务器上
curl -fsSL https://get.docker.com/rootless | sh
systemctl --user enable docker
```

### 次选：sudoers 白名单

```bash
# /etc/sudoers.d/deploy-docker
deploy ALL=(root) NOPASSWD: /usr/bin/docker stop, /usr/bin/docker rm, /usr/bin/docker run, /usr/bin/docker load, /usr/bin/docker inspect
```

### 禁止

不要将通用运维账号直接加入 `docker` 组用于自动化部署。

## nginx reload 权限

Vue 静态部署会执行 `nginx -s reload`（或 `deploy.nginx_reload_cmd` 指定的命令），该命令需要 nginx master 权限，普通 deploy 用户通常无权执行。两种方案：

**方案 A（推荐）：自定义 reload 命令 + sudoers 白名单**

配置：

```yaml
deploy:
  nginx_reload: true
  nginx_reload_cmd: "sudo /usr/sbin/nginx -s reload"
```

sudoers：

```bash
# /etc/sudoers.d/deploy-nginx
deploy ALL=(root) NOPASSWD: /usr/sbin/nginx -s reload
```

**方案 B**：将 nginx 配置目录的写权限 + reload 委托给 deploy 用户所属组。

## SSH host key 校验（已知 debt）

第一版 SSH 连接使用 `InsecureIgnoreHostKey`，**不校验远端 host key，存在中间人攻击风险**。生产环境加固：在运行 deploy 的机器上预先 `ssh-keyscan <host> >> ~/.ssh/known_hosts`，并在 `remote/ssh.go` 中将 `HostKeyCallback` 改为 `ssh.FixedHostKey(...)` 或 `knownhosts.New(...)`。

## 回滚说明

- `deploy --project <name> --rollback`：回滚到**上一版本**（history 最新一条是当前线上版本，取倒数第二条）
- `--to <commit>` 或 `--to <index>`：回滚到指定版本
- Docker 回滚需要旧镜像仍在远端
- JAR 回滚会恢复 `.bak` 备份
- Vue 静态回滚会恢复 `.bak` 目录
- history.jsonl 保留最近 10 条，同时充当审计日志

## 故障排查 FAQ

### Q: `${GITHUB_TOKEN}` 报错未设置？

A: 确保 `export GITHUB_TOKEN="ghp_xxxx"` 后再运行 deploy。

### Q: SSH 连接失败？

A: 检查 `ssh_key` 路径是否正确，`~` 会自动展开。优先用私钥认证。

### Q: docker build 失败？

A: 确保本地已安装 Docker 且 docker daemon 在运行。

### Q: 健康检查一直失败？

A: 检查 `initial_delay` 是否足够长（Java Spring Boot 建议 15s+），`url` 是否正确。

### Q: 如何回滚？

A: `deploy --project <name> --rollback`。Docker 回滚需要旧镜像仍在远端。

### Q: proxy 配置失败（nginx/caddy 未安装）导致部署失败？

A: 工具会在写入配置前检测 nginx/caddy 是否安装，未安装时报错终止。如果不需要 proxy 功能，移除 `reverse_proxy` 配置段；如果希望
proxy 失败不阻断部署，设 `required: false`。
