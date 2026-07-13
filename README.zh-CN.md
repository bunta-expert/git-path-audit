<h1 align="center">git-path-audit</h1>

<p align="center">
  <strong>找出在 Windows、macOS 和 Linux 之间发生冲突、含义变化或无法检出的 Git 路径。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.ko.md">한국어</a> ·
  <strong>简体中文</strong> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <a href="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/bunta-expert/git-path-audit"><img alt="Go 文档" src="https://pkg.go.dev/badge/github.com/bunta-expert/git-path-audit.svg"></a>
  <a href="LICENSE"><img alt="许可证：MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

> 本文档是英文 [README.md](README.md) 的简体中文译本。英文文档是最新的权威版本；命令、规则 ID 和实际 CLI 输出为保持接口一致而保留原文。

`git-path-audit` 是一个只读命令行审计工具，用于检查 Git 中保存的路径名。它能在问题影响其他贡献者或误导审阅者之前，发现跨平台检出风险、Unicode 歧义、与 Windows 不兼容的名称以及不可见格式字符。

它以 Git 元数据作为事实来源。它**不会**遍历工作树、读取文件内容、重命名文件或修改仓库。

## 为什么需要它？

Git 可以保存当前文件系统无法安全表示的路径名。一个仓库可能在某台机器上正常工作，却在另一台机器上失败，或者让不同路径悄无声息地发生冲突。

常见示例如下：

```text
# Same letters, different Unicode normalization

docs/한글.md
docs/한글.md

# Distinct on a case-sensitive volume, conflicting elsewhere

src/Foo.ts
src/foo.ts

# Reserved or rewritten by Windows

assets/CON.txt
docs/readme.

# Visually deceptive

review/ab\u{202E}cd.txt
```

扫描会使用稳定的规则 ID 和经过安全转义的路径报告问题：

```text
ERROR GPA102 unicode-normalization-collision: "docs/한글.md" — paths collide after Unicode NFC and NFD normalization related=["docs/한글.md"]
ERROR GPA103 ascii-case-collision: "src/Foo.ts" — paths collide after ASCII-only case folding related=["src/foo.ts"]
ERROR GPA203 windows-reserved-device-name: "assets/CON.txt" — path contains 1 Windows reserved device-name occurrence(s)
WARNING GPA105 bidi-control: "review/ab\u{202E}cd.txt" — path contains U+202E RIGHT-TO-LEFT OVERRIDE
Scanned 6 unique path(s): 3 error(s), 1 warning(s), 0 note(s).
```

_以上示例经过简化；实际诊断还会包含路径组件详情和规则帮助 URI。_

## 检查内容

| 类别 | 示例 | 规则 |
|---|---|---|
| 原始路径有效性 | 无效 UTF-8、空组件或类似路径遍历的组件 | `GPA001`–`GPA002` |
| Unicode 规范化 | 非 NFC 名称、NFC/NFD 冲突 | `GPA101`–`GPA102` |
| 大小写可移植性 | ASCII 大小写冲突、启发式 Unicode 完整大小写折叠冲突 | `GPA103`–`GPA104` |
| 审阅安全性 | 双向文本控制字符和部分不可见格式字符 | `GPA105`–`GPA106` |
| Windows 兼容性 | 禁止字符、控制字符、设备名、末尾点号/空格、有限范围的规范路径冲突 | `GPA201`–`GPA205` |

精确条件、严重级别和已知取舍请参阅[规则目录](docs/RULE_CATALOG.md)。

## 安装

### 要求

- 安装或构建需要 **Go 1.25 或更高版本**
- 扫描 index、staged 和 tree 需要 **Git 2.45 或更高版本**

`--stdin0` 不会调用 Git，因此即使未安装 Git 也可以使用。

安装带标签的发行版：

```bash
go install github.com/bunta-expert/git-path-audit/cmd/git-path-audit@v0.0.1
```

在 POSIX shell 中，请确保 Go 的二进制目录位于 `PATH` 中：

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

由于可执行文件名为 `git-path-audit`，Git 可以将它识别为子命令：

```bash
git path-audit scan
```

### 从源码构建

在 POSIX shell 中从源码构建：

```bash
git clone https://github.com/bunta-expert/git-path-audit.git
cd git-path-audit
go build -o git-path-audit ./cmd/git-path-audit
./git-path-audit scan
```

在 Windows 上使用相同的 `go build` 包参数，然后运行生成的 `git-path-audit.exe`。

## 用法

默认输入源是当前仓库的 index。

```bash
# Audit every tracked path in the index
git-path-audit scan

# The `scan` subcommand is optional
git-path-audit .

# Audit staged added, copied, modified, and rename-destination paths
git-path-audit scan --staged

# Audit a named tree or revision without trusting the working-tree layout
git-path-audit scan --tree HEAD

# Audit another repository
git-path-audit scan ../another-repository

# A descendant still selects that repository's complete index
git-path-audit scan ../another-repository/packages/widget
```

### 合成路径和无法检出的路径

`--stdin0` 接受以 NUL 分隔的原始路径记录。它适用于测试，也适用于宿主文件系统无法实际创建的名称。在 POSIX shell 中：

```bash
printf 'src/Foo.ts\0src/foo.ts\0' | git-path-audit scan --stdin0
```

如果最后一条记录非空，可以省略其末尾的 NUL。

## 输入源模式

一次必须且只能启用一种输入源模式。

| 模式 | 调用方式 | 输入 |
|---|---|---|
| Index | `git-path-audit scan` | 所选仓库完整 index 中的所有已跟踪路径 |
| Staged | `git-path-audit scan --staged` | 仓库范围内 staged 的 `A/C/M/R` 目标路径；排除已删除路径 |
| Tree | `git-path-audit scan --tree <revision>` | 已验证 Git tree-ish 中的所有递归路径 |
| stdin0 | `git-path-audit scan --stdin0` | 从标准输入读取的任意 NUL 分隔原始路径字节 |

### 仓库全范围扫描

对于所有基于 Git 的模式，仓库参数既可以是所选工作树的根目录，也可以是同一文件系统上 Git 能够发现的任意后代目录。两种形式都会扫描整个所选仓库，而不是只扫描指定目录或当前目录；所有原始路径都相对于仓库根目录输出。例如，以下两个命令会选择同一个 index 并生成相同报告：

```bash
git-path-audit scan /work/project
git-path-audit scan /work/project/packages/widget
```

因此，即使从 `packages/widget` 运行，根目录级别的检测项仍会被报告；该目录中的路径会输出为 `packages/widget/file.go`，而不是 `file.go` 或带有 `../` 的形式。即使仓库配置或用户配置设置了 `diff.relative`，staged 扫描也会强制执行这一契约，不能排除后代目录之外的路径，也不能重写其名称。Tree 扫描同样会枚举完整的所选 tree。

版本 `0.0.1` 不提供子树扫描模式：传入后代目录是在选择仓库，而不是缩小扫描范围。Git 的默认发现机制不会跨越文件系统挂载边界，因此当后代目录位于不同文件系统时，请直接传入工作树根目录。`--stdin0` 不受影响：它直接接受所提供的原始路径记录，不接收仓库参数，也不执行 Git 发现。

基于 Git 的扫描会直接调用 Git，禁用仓库 fsmonitor hook 和 optional lock，禁止延迟对象获取，并使用 NUL 分隔的 plumbing 输出。仓库参数具有最终权威性：继承的 Git 变量无法替换为另一个仓库、index、object store、工作树、ref namespace 或发现策略。环境变量名按不区分大小写的方式隔离，包括重复项，同时不会修改父进程。如果 partial clone 缺少 tree 扫描所需对象，命令会离线失败，而不会联系 promisor remote。

Tree 扫描会有意遵循所选仓库中保存的普通 `refs/replace/` 替换引用，但会忽略继承的替换控制。仅存在于 receive-hook quarantine 中的对象不属于 `v0.0.1` 基于 Git 的契约范围；请在对象提升后运行，或使用 `--stdin0` 提供路径。确切的子进程环境策略参见 [ADR 0003](docs/decisions/0003-isolate-repository-local-git-environment.md)，仓库范围 plumbing 决策参见 [ADR 0004](docs/decisions/0004-make-git-backed-scans-repository-wide.md)。

## 输出格式

默认格式为文本。JSON 和 SARIF 2.1.0 具有确定性，适合自动化处理。

```bash
git-path-audit scan --format json > git-path-audit.json
git-path-audit scan --tree HEAD --format sarif > git-path-audit.sarif
```

机器可读报告通过 `raw_path_base64` 无损保留每条路径。有效 UTF-8 路径还可能出现在便捷的 `path` 字段中，而 `display_path` 始终会为显示而进行安全转义。报告不包含时间戳、本地仓库绝对路径、随机标识符、原始控制字节或 ANSI 序列。

### 退出码

| 退出码 | 含义 |
|---:|---|
| `0` | 扫描完成且没有 error 级别的检测项；未设置 `--strict` 时允许 warning；只有 note 的报告仍视为成功 |
| `1` | 至少存在一个 error 级别的检测项，或在 `--strict` 下至少存在一个 warning |
| `2` | 调用无效、Git/输入源失败、输入格式错误或报告/写入失败 |

在 CI 中需要让 warning 也阻止变更时，请使用 strict 模式：

```bash
git-path-audit scan --strict
```

## GitHub Actions

最小化检查可以安装固定版本，然后审计已检出的 index：

```yaml
name: Path portability

on:
  pull_request:
  push:
    branches: [main]

permissions:
  contents: read

jobs:
  audit-paths:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0 # v7.0.0
        with:
          persist-credentials: false

      - uses: actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16 # v6.5.0
        with:
          go-version: '1.25.x'

      - name: Install git-path-audit
        run: go install github.com/bunta-expert/git-path-audit/cmd/git-path-audit@v0.0.1

      - name: Audit tracked paths
        run: git-path-audit scan --strict
```

若要接入 GitHub code scanning，请生成 SARIF，并使用适合你仓库权限设置的 GitHub `upload-sarif` action 上传。

## 安全性与确定性

路径名被视为不可信的字节输入。

- 直接调用 Git，绝不经由 shell。
- 不会把仓库文件和 blob 作为扫描输入读取。
- 绝不重命名、规范化、删除或修改被审计路径。
- 原始字节独立于 Unicode 解释进行保留。
- ANSI 控制符、换行符、无效字节、bidi 控制符以及部分不可见字符会在呈现边界被转义。
- JSON 和 SARIF 使用 base64 和确定性排序保留原始路径身份。
- 在 `v0.0.1` 行为契约中，Unicode 规范化和完整大小写折叠行为固定为 **Unicode 15.0.0**。
- Git 取消和 deadline 失败会产生操作错误退出码 `2`，stdout 不输出报告，stderr 只输出一行有长度上限且安全编码的诊断。

安全报告流程和安全边界请参阅 [SECURITY.md](SECURITY.md)，实现细节请参阅 [ARCHITECTURE.md](docs/ARCHITECTURE.md)。

## 范围与限制

`git-path-audit` 实现的是保守的可移植性模型。它不是 APFS、HFS+、NTFS、FAT、SMB、所有区域设置或构建在这些文件系统之上的所有 API 的精确模拟器。

版本 `0.0.1` 有意不提供以下功能：

- 精确的 NTFS 8.3 别名行为或与 Git `core.protectNTFS` 完全等价的行为；
- 精确的 HFS 保护行为；
- 路径长度策略；
- 模糊同形字符或混合文字系统检测；
- 未跟踪文件或文件内容扫描；
- 基线、抑制规则或仓库配置；
- 自动重命名或修复操作；
- 限定于子树的 Git 扫描（传入后代目录仍会选择完整仓库）；
- 依赖尚未提升的 quarantine 对象的 receive-hook 扫描；
- 继承的 Git ref namespace，或跨文件系统边界的非默认仓库发现（请改为传入仓库根目录）。

结果为空只表示没有路径违反当前版本已文档化的规则，并不保证每个文件系统都能接受每一次检出。

## 文档

以下详细技术文档目前以英文提供。

- [产品规范](docs/PRODUCT_SPEC.md)
- [规则目录](docs/RULE_CATALOG.md)
- [架构](docs/ARCHITECTURE.md)
- [Unicode 版本决策](docs/decisions/0001-freeze-unicode-15.md)
- [JSON 帮助 URI 决策](docs/decisions/0002-add-json-finding-help-uri.md)
- [Git 环境隔离决策](docs/decisions/0003-isolate-repository-local-git-environment.md)
- [仓库全范围 Git 输入源决策](docs/decisions/0004-make-git-backed-scans-repository-wide.md)
- [贡献指南](CONTRIBUTING.md)
- [安全策略](SECURITY.md)
- [变更日志](CHANGELOG.md)

## 贡献

欢迎提交 bug 报告和范围明确的 pull request。路径处理与安全高度相关，因此对于无法在所有宿主系统上安全表示的文件名，行为变更应包含使用原始 NUL 分隔 fixture 的回归测试。

提交变更前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。对于可被利用的路径 payload，请使用 GitHub 的 private vulnerability reporting，而不是公开 issue。

## 许可证

[MIT](LICENSE) © 2026 bunta-expert
