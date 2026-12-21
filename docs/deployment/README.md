# Cloudy Server 部署与运维文档索引

本页汇总 Windows、Linux 原生、Docker / Compose 与 NAS 四类部署方式，以及反向代理、回环 HTTPS 预演与资源压测脚本入口。

## 分平台部署指南

- [Windows 独立部署指南](windows.md)：普通用户一键创建、首次向导预检、独立导出 ZIP、反代配置与升级回退。
- [Linux 原生服务端部署指南](linux.md)：Linux `amd64`/`arm64` 打包部署、`systemd` 服务、环境变量与命令行管理脚本（当前已完成交叉编译与打包，待真实 Linux 主机实机验证）。
- [Docker 与 Compose 部署指南](docker.md)：多阶段 `Dockerfile`、非 root 最低权限运行、数据持久化卷、健康检查与升级回退（当前宿主机无 Docker，容器实际运行待环境具备后验证）。
- [NAS 部署指南](nas.md)：面向普通用户的群晖 Container Manager、威联通 Container Station 及通用 Docker NAS 部署步骤与排障（无实机，未宣称特定品牌实机验收）。

## 专项参考与运维手册

- [Windows HTTPS 部署与回滚手册](../../scripts/server/DEPLOY-AND-ROLLBACK.md)：覆盖回环服务、反向代理、路径白名单、升级与回退操作。
- [Windows HTTPS 验收检查表](../../scripts/server/WINDOWS-HTTPS.md)：覆盖部署前主机核查、证书、权限与回环预演核对项。
- [私人云使用与验收指南](../server/private-cloud.md)：涵盖独立 Cloudy Server 首次向导、多用户与设备管理、同步范围与备份恢复。
- [Windows 服务端随包说明](../server/windows-server.txt)：随独立 Windows Server 压缩包分发的 `README.txt` 原文。

## 运维脚本与配置模板

- Docker / Compose：`scripts/server/docker/Dockerfile`、`scripts/server/docker/Dockerfile.dockerignore`、`scripts/server/docker/docker-compose.example.yml`
- Linux / systemd：`scripts/server/linux/cloudy-server.service`、`scripts/server/linux/cloudy-server.env.example`、`scripts/server/linux/manage-server.sh`、`scripts/server/linux/build-linux-packages.ps1`
- 反向代理模板：`scripts/server/reverse-proxy/Caddyfile.example`、`scripts/server/reverse-proxy/nginx.conf.example`
- Windows 服务管理脚本：`scripts/server/manage-server.ps1`
- 回环 HTTPS 预演脚本：`scripts/server/rehearsal/run.ps1`
- 服务端资源压测采样：`scripts/server/measure/README.md`
