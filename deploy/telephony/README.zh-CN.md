# CellHarbor 电话与公网服务部署包

此目录将 Asterisk、CellHarbor 证书（ACME）和 ddns-go 的部署所需文件集中管理。它**不**包含生产配置、证书私钥、SIP 密码、DDNS API Token、域名或 SIM 信息。

## 目录

- `asterisk/`：EC2x/EC25 的 Asterisk 示例配置及内置 SIP 分机 `1001`；语音 AT 端口固定为 `/dev/ttyUSB2`。
- `systemd/`：Asterisk 与 CellHarbor 的端口隔离，以及 ddns-go 更新服务。
- `ddns-go/`：Docker Compose 和不含凭据的 ddns-go 配置模板。
- `acme/`：CellHarbor ACME 配置模板。

`asterisk/modules/linux-amd64/chan_quectel.so` 是已验证的蜂窝语音驱动（Asterisk 22.5.2、linux/amd64）。其 GPL-2.0 源码与许可证位于同一目录下的 `source/`；不匹配的 Asterisk 版本或 arm64/armv7 必须从源码重新构建，不能加载此二进制文件。

## chan_quectel 蜂窝语音驱动

该驱动让 Asterisk 通过 Quectel modem 发起和接收蜂窝电话，是 `Dial(Quectel/...)` 所需组件。没有它时，CellHarbor 的设备管理、短信、DDNS 和 ACME 仍可运行，但不能提供蜂窝语音。

随仓库提供的预编译文件位于：

```text
deploy/telephony/asterisk/modules/linux-amd64/chan_quectel.so
```

它只经过以下组合验证：

| 项目 | 固定值 |
| --- | --- |
| 系统架构 | Linux amd64 / x86_64 |
| Asterisk | 22.5.2 |
| 模块版本 | 1.1，revision `43gh=47cg` |
| SHA-256 | `bd31efabfd5fcf5437215b39dd71452780c6299815e7a93d92899b146f8b018f` |
| 运行库 | `libsqlite3.so.0`、`libasound.so.2`、glibc |

`install.sh` 只会在上述 Asterisk/amd64 组合中安装它到 `/usr/lib/x86_64-linux-gnu/asterisk/modules/chan_quectel.so`；不兼容时会停止并提示从源码构建。不要通过强制复制跳过该检查，否则 Asterisk 可能拒绝加载模块或异常退出。

安装后验证：

```sh
sudo systemctl restart asterisk
sudo asterisk -rx 'module show like quectel'
sudo asterisk -rx 'quectel show version'
```

预期能看到 `chan_quectel.so` 状态为 `Running`，并显示模块版本。再确认 `/etc/asterisk/quectel.conf` 中的 `data=/dev/ttyUSB2`，且 CellHarbor 只持有 `/dev/ttyUSB3`。

驱动遵循 GPL-2.0。完整对应源码、版权和许可证位于 `asterisk/modules/linux-amd64/source/`，来源固定为 `IchthysMaranatha/asterisk-chan-quectel` commit `3d45c7f072131296a7e3c1a4faf5bb18751dbd87`。在 arm64、armv7 或其他 Asterisk 版本上，应使用这份源码和目标机的 Asterisk 开发头文件重新构建，随后再部署生成的 `.so`。

## 初次安装

在已安装 CellHarbor、Asterisk、Docker Compose 的 Debian/Ubuntu 主机执行：

```sh
sudo ./deploy/telephony/install.sh
```

脚本只会安装 systemd drop-in、ddns-go 更新服务和缺失的模板；不会覆盖已有的 Asterisk、ddns-go 或 ACME 生产配置。安装后执行：

```sh
sudoedit /opt/ddns-go/.ddns_go_config.yaml
sudoedit /opt/cellharbor/infrastructure/acme.json
sudo systemctl daemon-reload
sudo systemctl restart asterisk cellharbor
docker compose -f /opt/ddns-go/compose.yaml up -d
```

在 Asterisk 启用示例前，先将号码、分机和密码替换为自己的值；这些文件仅作为参考，安装脚本不会写入 `/etc/asterisk`，避免覆盖既有 PBX 配置。

`extensions_ec20.conf.example` 的来电规则会拨打内置分机 `1001`。新机器还原时，必须同时安装 `pjsip_ec20.conf.example`，并使用唯一随机密码：

```sh
sudo install -o root -g asterisk -m 0640 \
  deploy/telephony/asterisk/pjsip_ec20.conf.example /etc/asterisk/pjsip_ec20.conf
sudoedit /etc/asterisk/pjsip_ec20.conf
```

确认 `/etc/asterisk/pjsip.conf` 有 `#include "pjsip_ec20.conf"`，以及 `/etc/asterisk/extensions.conf` 有 `#include "extensions_ec20.conf"`，然后执行 `sudo asterisk -rx 'pjsip reload'` 与 `sudo asterisk -rx 'dialplan reload'`。若没有安装 1001，Asterisk 仍能启动，但来电拨号会失败；这是配置不完整，而非 CellHarbor 或 modem 错误。

## 端口所有权

| 服务 | 固定端口 | 用途 |
| --- | --- | --- |
| Asterisk / chan_quectel | `/dev/ttyUSB2` | 蜂窝语音 AT/URC |
| CellHarbor | `/dev/ttyUSB3` | 设备管理 AT |

systemd 使用 `DevicePolicy=closed` 强制隔离。若 modem 的 USB 枚举顺序与此不同，先修正 udev 规则或硬件端口映射，不能通过让两个服务共享同一 AT 端口来解决。

## 更新 ddns-go

```sh
sudo systemctl start ddns-go-update.service
```

该操作拉取 `jeessy/ddns-go:latest`，并保留 `/opt/ddns-go/.ddns_go_config.yaml` 中的本机凭据。
