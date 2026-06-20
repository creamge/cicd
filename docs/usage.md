# 使用文档

## 配置字段全说明

### 顶层结构

| 字段 | 说明 |
|------|------|
| `github` | 全局 GitHub 配置 |
| `servers` | 服务器池 |
| `projects` | 项目列表 |

### github

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| token | string | 是 | GitHub Token，用 `${VAR}` 引用环境变量 |
| default_branch | string | 否 | 默认分支，默认 `main` |
| use_system_git | bool | 否 | 设 true 降级用系统 git（LFS/submodule 项目） |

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

| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| type | string | 是 | `vue` / `java` / `python` |
| github.repo | string | 是 | 仓库地址（如 `my-org/repo`） |
| github.branch | string | 否 | 分支，默认用全局 |
| build.command | string | 视情况 | 非 Docker 必填；Docker 可选 |
| build.artifact_dir | string | vue | 构建产物目录 |
| build.artifact_file | string | java jar | 构建产物文件 |
| build.dockerfile | string | docker | Dockerfile 路径 |
| build.image_name | string | docker | 镜像名 |
| server | string | 是 | 引用 servers 中的名称 |
| deploy.mode | string | java/python | `jar`/`docker`/`raw` |
| deploy.target_dir | string | jar/raw/vue | 部署目标目录 |
| deploy.start_cmd | string | jar/raw | 启动命令 |
| deploy.stop_cmd | string | jar/raw | 停止命令 |
| deploy.container_name | string | docker | 容器名 |
| deploy.ports | []string | docker | 端口映射 |
| deploy.env | []string | docker | 环境变量 |
| deploy.nginx_reload | bool | vue | 是否 reload nginx |
| deploy.nginx_reload_cmd | string | vue | 自定义 reload 命令（默认 `nginx -s reload`，常需 sudo） |
| health_check | object | 否 | 健康检查配置 |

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
