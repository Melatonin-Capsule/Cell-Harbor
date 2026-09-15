# Asterisk SIP 用户管理

本分支在 VoHive 的登录后导航中增加了 **Asterisk 用户**（`/#/asterisk`）。

## 当前功能

- 新建、修改名称、重置密码、启用/停用、删除 SIP 分机。
- 每个账号允许注册 1–5 个设备。
- 通过 Asterisk CLI 显示实时分机和注册情况；已注册不代表当前网络一定可达。
- 独立草稿存储、脱敏配置预览、显式应用与 `pjsip reload`。
- 原有配置账号只读展示，应用时拒绝覆盖冲突的分机号。
- 重载报错或期望分机未加载时恢复之前的生成配置，并重新加载。
- 继承 VoHive 管理员登录鉴权；密码不通过读取接口返回。

“用户”指 Groundwire 等软电话的 SIP 账号，并不是多管理员或网页角色权限。

## 接入现有 Asterisk

1. 先备份 Asterisk 配置。该页面只管理 `pjsip_vohive_users.conf`，不修改原来的 `pjsip_ec20.conf`。
2. 在 `/etc/asterisk/pjsip.conf` 中增加一行：

   ```ini
   #tryinclude "pjsip_vohive_users.conf"
   ```

3. 新版 VoHive 进程须能执行 `asterisk -rx`、访问 Asterisk 控制套接字，并在配置目录创建文件。生成文件为 0640，沿用 `pjsip.conf` 的属主/属组；请确保 Asterisk 可以读取。不要将控制套接字设为所有人可写。
4. 登录页面创建分机（例如 1002），保存后点击“应用配置”。
5. Groundwire 使用该分机号作为 SIP 用户名/认证用户名，并输入创建时的密码；服务器地址与端口沿用现有账号。

部署变量（只在服务器环境设置，网页不能修改路径）：

| 变量 | 默认值 |
| --- | --- |
| `VOHIVE_ASTERISK_DATA_DIR` | `data/asterisk`，相对于进程工作目录 |
| `VOHIVE_ASTERISK_CONFIG_DIR` | `/etc/asterisk` |

用户草稿文件为 `users.json`，权限 0600，其中包含 SIP 密码，应与主配置一起保护和备份。

## 行为边界

- 生成账号使用这台机器已有的 `ec20-remote` 拨号上下文、ulaw/alaw、IPv6 RTP 和 NAT 兼容选项。用于其他机器时需先提供相应上下文。
- 本页不配置传输监听、TLS 证书或 SIP 域名。沿用 Asterisk 的现有传输配置。
- 名称目前仅用于管理列表，不修改来电显示。
- 保存为草稿；停用、删除、重置密码都要应用后才生效。不会主动挂断已建立的通话。
- 现有来电规则仍指向 1001，不会自动新增振铃组。
- 原有账号目前不可在页面导入或编辑，避免无意接管手写配置。
- 短信转接、DDNS、证书管理不属于本次提交，仍待后续实现。
- 此次开发不自动替换生产二进制、不停用 VoHive，也不让第二个实例访问模组。

## 构建和验证

```sh
npm ci --prefix web
npm run build --prefix web
mkdir -p internal/web/dist
cp -R web/dist/. internal/web/dist/
mkdir -p dist
GOWORK=off CGO_ENABLED=0 go build -trimpath -buildvcs=false -tags 'with_utls nomsgpack' -o dist/vohive-asterisk ./cmd/vohive
GOWORK=off CGO_ENABLED=0 go test -tags 'with_utls nomsgpack' ./... -count=1
(cd web && node --import tsx --test tests/*.test.ts)
```

完整 Go 测试也会编译嵌入网页的主程序，必须先完成前端构建和资源复制。
本机 Go 工具位于 `/root/vohive-build-tools/go/bin`，运行上述命令前可将该目录加入 `PATH`。

Asterisk 测试使用临时目录和假的 CLI 响应，不会创建真实 SIP 用户、拨号或发送短信。全项目测试还需要允许本机临时端口监听。上线后还需要用测试账号验证实际注册、停用和外呼。

## 查看页面

构建产物是 `dist/vohive-asterisk`，已嵌入网页资源，无需另起前端开发服务器。
本机当前服务运行 `/opt/vohive/bin/vohive`，工作目录是 `/opt/vohive`，监听端口为 7575。
构建不会自动替换该服务，部署新版程序后才会出现新菜单。

需要部署时，在服务器执行以下命令（会短暂停止 VoHive）：

```sh
cd /root/vohive-1239t
backup_dir="/root/vohive-deploy-backup-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -m 700 "$backup_dir"
systemctl stop vohive
cp -a /opt/vohive/bin/vohive /opt/vohive/config /opt/vohive/data "$backup_dir/"
install -m 0755 dist/vohive-asterisk /opt/vohive/bin/vohive
systemctl start vohive
systemctl status vohive --no-pager
```

确认服务启动后，打开原来的 VoHive 地址，登录并选择 **Asterisk 用户**，或访问
`http://服务器地址:7575/#/asterisk`。首次可查看状态和保存用户草稿；要应用到实际
Asterisk，先完成本文的“接入现有 Asterisk”步骤。
