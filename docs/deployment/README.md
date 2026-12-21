# Cloudy Server 部署与运维文档索引

服务端实际部署脚本、反向代理模板与检查清单位于 `scripts/server/`，本页作为 `docs/deployment/` 的统一导航入口，避免与脚本同目录的配置模板产生双份维护漂移。

## 核心部署手册

- [Windows HTTPS 部署与回滚手册](../../scripts/server/DEPLOY-AND-ROLLBACK.md)：覆盖回环服务、反向代理、路径白名单、升级与回退操作。
- [Windows HTTPS 验收检查表](../../scripts/server/WINDOWS-HTTPS.md)：覆盖部署前主机核查、证书、权限与回环预演核对项。
- [私人云使用与验收指南](../server/private-cloud.md)：涵盖独立 Cloudy Server 首次向导、多用户与设备管理、备份恢复与无界面命令。
- [Windows 服务端随包说明](../server/windows-server.txt)：随独立 Windows Server 压缩包分发的 `README.txt` 原文。

## 运维脚本与配置模板

- 反向代理模板：`scripts/server/reverse-proxy/Caddyfile.example`、`scripts/server/reverse-proxy/nginx.conf.example`
- Windows 服务管理脚本：`scripts/server/manage-server.ps1`
- 回环 HTTPS 预演脚本：`scripts/server/rehearsal/run.ps1`
- 服务端资源压测采样：`scripts/server/measure/README.md`
