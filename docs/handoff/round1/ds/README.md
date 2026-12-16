# build/ds-evidence 证据索引

最终提交：de959d53ecd9718325076a718d8135c00c01893d（codex/ds-unified）
基线：b971e546fb65742d7e7473870befba6d76e0981a

| 文件/目录 | 内容 |
| --- | --- |
| progress.md | 开发进度记录（阶段、提交、命令、结果、下一步） |
| REVIEW.md | 按 03-REVIEW.md 模板填写的交付终审报告 |
| 最终测试结果.md | Inspect/Quick/Full/Desktop/Upgrade 结果总表与路径 |
| baseline-inventory.md | 阶段 A-3 包/文件归属记录（候选，未清理） |
| legacy-residual.md | 旧平台依赖剩余快照（91 文件，未清理） |
| SHA256SUMS.txt | 顶层 SHA-256 清单（引用 final/ 下 14 个文件） |
| 新增依赖清单.md | 新增依赖清单（无第三方新增） |
| 已清理的历史功能清单.md | 已清理历史功能清单（本轮无已清理项，仅结构准备） |
| 已知问题及未完成事项.md | 未完成事项与已知问题 |
| final/ | 最终 Windows 交付物：Windows 可执行程序、完整资源目录、安装包、便携包、cloudyd 服务端、sourcepack/migrate-library 工具、SHA256SUMS.txt |
| stage-logs/ | 阶段测试原始日志 |
| 20261216-203801-83980-Full/ | Full 全量测试 run.log |
| 20261216-204657-57936-Desktop/ | Desktop 隔离验收+打包 run.log、screenshots、package、cloudyd.exe、artifacts.csv |
| 20261216-204912-60212-Upgrade/ | Upgrade 双版本签名升级 run.log |
| 20261216-205116-84260-Inspect/ | 最终 Inspect run.log（内部 netease 导入 91） |
| 20261216-203743-72032-Quick/ | 改后 Quick run.log |
| 20261216-203006-59488-Inspect / 203011-67016-Quick | 基线（b971e54）Inspect/Quick |
| 20261216-201715-85552-Inspect / 201723-82636-Quick | 交接前基线证据（codex/clean-client，b971e54） |

截图：build/ds-evidence/20261216-204657-57936-Desktop/screenshots（light-* 7 张、dark-* 7 张、local.png 1 张，均为本轮隔离验收新生成）。
SHA-256：build/ds-evidence/final/SHA256SUMS.txt（14 项）。
