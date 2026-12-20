# scripts/review 独立验收入口

## 核对 Windows 分片跳过的测试

同一候选的 Full 日志和专项复测日志放在同一个 Tests 目录中。先核实提交和运行环境一致。辅助脚本只核对测试名、分片、包名和日志行号，不校验构建身份。使用完整的 `go test -v` 日志，失败后保留原件并单独提供复测日志。

```powershell
./scripts/review/skips-test.ps1
$tests = 'build/windows-candidate/RC11/Tests'
$logs = 'candidate-final','playlist-auth','render0','render1','render2','walk' |
    ForEach-Object { "$tests/$_.log" }
./scripts/review/skips.ps1 -Full "$tests/Full.log" -Rerun $logs -Output "$tests/recheck.csv"
```

若 Windows 跳过项缺少对应的 internal/app 通过记录，或日志含失败、分片统计不一致，命令返回错误。输出不会覆盖已有文件。两项仅适用于 macOS 的交互保留单独状态。

从任意目录、任意完整克隆路径调用（路径可以包含空格）：

```powershell
pwsh -NoProfile -File scripts/review/verify.ps1 -Count 5
```

`verify.ps1` 每次创建一个独立的 `build/ds-round2-final/probes/<时间>-<PID>` 日志目录，不写源码、不改工作树。`-OutputDir` 可覆盖输出根目录。

## 三个独立测试集（共 28 项）

| 组名 | 文件 | 用例数 | 说明 |
| --- | --- | ---: | --- |
| round1 | `round1/review_test.go.txt`、`round1/identity_test.go.txt` | 5 | 第一轮独立复审 `TestCodexReview*` |
| round2 | `round2/edge_test.go.txt`、`round2/more_test.go.txt` | 10 | 第二轮独立复审 `TestEdge*` |
| review | `review/extra.go.txt`、`review/more.go.txt`、`review/player.go.txt` | 13 | 第二轮返修独立复审 `TestIndependent*`，原文来自 `build/codex-review-b4fb99f/` 的 `extra.go.txt`、`more.go.txt`、`player.go.txt` |

`review` 三个文件与 `build/codex-review-b4fb99f/` 原件的 SHA-256 完全一致（`73E76212…`、`51961A50…`、`BCAE6846…`），没有修改断言或辅助函数。原复审证据目录保持原样。

## 运行方式

- 每个组构造 Go `-overlay` 映射到仓库内不存在的虚拟文件名（分别 `codex_*_test.go`），只对 `go test` 生效，不向工作树写文件。
- 用测试函数名生成精确正则，只跑该组的 28 个函数；不使用过宽前缀（例如 `^TestIndependent` 会命中旧 `internal/app/independent_*_test.go` 的同名系列，故用名单精确匹配）。
- 自动判定：`go test` 退出码非零、执行异常（例如 go 不可用、编译失败）、`--- FAIL`、`--- SKIP`、`no tests to run`、总数不等于 `Count × 28`，以及每个用例的 `--- PASS: 名字` 次数不等于 `Count`（含零匹配）都会失败并写明原因。
- `summary.txt` 的每行形如 `round1 exit=0 pass=5/5 fail=0 skip=0 result=PASS`，最后一行给出 `TOTAL`。原始 `go test -v` 输出在该次目录的 `round1.log`、`round2.log`、`review.log`。
- 根路径来自 `$PSScriptRoot`，不含任何原机绝对路径；所有路径访问使用 `-LiteralPath` 并加引号，换机、换盘符及含空格路径可重复运行。

`-Count 5` 时 3 组分别应有 5×5、10×5、13×5 个 PASS（25/25、50/50、65/65），合计 140/140，无跳过。
