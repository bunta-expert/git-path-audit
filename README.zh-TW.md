<h1 align="center">git-path-audit</h1>

<p align="center">
  <strong>找出在 Windows、macOS 與 Linux 之間發生衝突、含義改變或無法簽出的 Git 路徑。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <strong>繁體中文</strong> ·
  <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <a href="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/bunta-expert/git-path-audit"><img alt="Go 文件" src="https://pkg.go.dev/badge/github.com/bunta-expert/git-path-audit.svg"></a>
  <a href="LICENSE"><img alt="授權條款：MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

> 本文件是英文 [README.md](README.md) 的繁體中文譯本。英文文件是最新的權威版本；命令、規則 ID 與實際 CLI 輸出為了保持介面一致而保留原文。

`git-path-audit` 是一個唯讀命令列稽核工具，用來檢查 Git 中儲存的路徑名稱。它能在問題影響其他貢獻者或誤導審查者之前，找出跨平台簽出風險、Unicode 歧義、與 Windows 不相容的名稱，以及不可見的格式字元。

它以 Git 中繼資料作為事實來源。它**不會**走訪工作樹、讀取檔案內容、重新命名檔案或修改儲存庫。

## 為什麼需要它？

Git 可以儲存目前檔案系統無法安全表示的路徑名稱。某個儲存庫可能在一台電腦上正常運作，卻在另一台電腦上失敗，或讓不同路徑在沒有明顯警告的情況下發生衝突。

常見範例如下：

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

掃描會使用穩定的規則 ID 與經過安全逸出的路徑來回報問題：

```text
ERROR GPA102 unicode-normalization-collision: "docs/한글.md" — paths collide after Unicode NFC and NFD normalization related=["docs/한글.md"]
ERROR GPA103 ascii-case-collision: "src/Foo.ts" — paths collide after ASCII-only case folding related=["src/foo.ts"]
ERROR GPA203 windows-reserved-device-name: "assets/CON.txt" — path contains 1 Windows reserved device-name occurrence(s)
WARNING GPA105 bidi-control: "review/ab\u{202E}cd.txt" — path contains U+202E RIGHT-TO-LEFT OVERRIDE
Scanned 6 unique path(s): 3 error(s), 1 warning(s), 0 note(s).
```

_以上範例經過簡化；實際診斷還會包含路徑元件詳細資訊與規則說明 URI。_

## 檢查內容

| 類別 | 範例 | 規則 |
|---|---|---|
| 原始路徑有效性 | 無效 UTF-8、空白元件或類似路徑穿越的元件 | `GPA001`–`GPA002` |
| Unicode 正規化 | 非 NFC 名稱、NFC/NFD 衝突 | `GPA101`–`GPA102` |
| 大小寫可攜性 | ASCII 大小寫衝突、啟發式 Unicode 完整大小寫摺疊衝突 | `GPA103`–`GPA104` |
| 審查安全性 | 雙向文字控制字元與部分不可見格式字元 | `GPA105`–`GPA106` |
| Windows 相容性 | 禁止字元、控制字元、裝置名稱、結尾句點/空白、有限範圍的規範路徑衝突 | `GPA201`–`GPA205` |

精確條件、嚴重程度與已知取捨請參閱[規則目錄](docs/RULE_CATALOG.md)。

## 安裝

### 需求

- 安裝或建置需要 **Go 1.25 或更新版本**
- 掃描 index、staged 與 tree 需要 **Git 2.45 或更新版本**

`--stdin0` 不會呼叫 Git，因此即使未安裝 Git 也可以使用。

安裝已加上標籤的發行版本：

```bash
go install github.com/bunta-expert/git-path-audit/cmd/git-path-audit@v0.0.1
```

在 POSIX shell 中，請確認 Go 的二進位目錄位於 `PATH` 中：

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

由於執行檔名稱是 `git-path-audit`，Git 可以將它辨識為子命令：

```bash
git path-audit scan
```

### 從原始碼建置

在 POSIX shell 中從原始碼建置：

```bash
git clone https://github.com/bunta-expert/git-path-audit.git
cd git-path-audit
go build -o git-path-audit ./cmd/git-path-audit
./git-path-audit scan
```

在 Windows 上使用相同的 `go build` 套件參數，然後執行產生的 `git-path-audit.exe`。

## 用法

預設輸入來源是目前儲存庫的 index。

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

### 合成路徑與無法簽出的路徑

`--stdin0` 接受以 NUL 分隔的原始路徑記錄。它適合用於測試，也適合處理主機檔案系統無法實際建立的名稱。在 POSIX shell 中：

```bash
printf 'src/Foo.ts\0src/foo.ts\0' | git-path-audit scan --stdin0
```

如果最後一筆記錄不是空的，可以省略結尾的 NUL。

## 輸入來源模式

一次必須且只能啟用一種輸入來源模式。

| 模式 | 呼叫方式 | 輸入 |
|---|---|---|
| Index | `git-path-audit scan` | 所選儲存庫完整 index 中所有受追蹤的路徑 |
| Staged | `git-path-audit scan --staged` | 整個儲存庫內已暫存的 `A/C/M/R` 目的路徑；排除已刪除路徑 |
| Tree | `git-path-audit scan --tree <revision>` | 已驗證 Git tree-ish 中的所有遞迴路徑 |
| stdin0 | `git-path-audit scan --stdin0` | 從標準輸入讀取的任意 NUL 分隔原始路徑位元組 |

### 儲存庫完整範圍掃描

對所有以 Git 為基礎的模式而言，儲存庫參數可以是所選工作樹的根目錄，也可以是同一檔案系統上 Git 能夠找到的任意子目錄。兩種形式都會掃描整個所選儲存庫，而不是只掃描指定目錄或目前目錄；所有原始路徑都會以儲存庫根目錄為基準輸出。例如，下列兩個命令會選取相同的 index 並產生相同報告：

```bash
git-path-audit scan /work/project
git-path-audit scan /work/project/packages/widget
```

因此，即使從 `packages/widget` 執行，根目錄層級的檢測項目仍會被回報；該目錄中的路徑會輸出為 `packages/widget/file.go`，而不是 `file.go` 或包含 `../` 的形式。即使儲存庫或使用者設定指定了 `diff.relative`，staged 掃描也會強制執行此契約，不能排除子目錄以外的路徑，也不能改寫其名稱。Tree 掃描同樣會列舉完整的所選 tree。

版本 `0.0.1` 不提供子樹掃描模式：傳入子目錄是在選取儲存庫，而不是縮小掃描範圍。Git 的預設尋找機制不會跨越檔案系統掛載邊界，因此當子目錄位於不同檔案系統時，請直接傳入工作樹根目錄。`--stdin0` 不受影響：它直接接受提供的原始路徑記錄，不接受儲存庫參數，也不執行 Git 尋找。

以 Git 為基礎的掃描會直接呼叫 Git、停用儲存庫 fsmonitor hook 與 optional lock、禁止延遲物件擷取，並使用以 NUL 分隔的 plumbing 輸出。儲存庫參數具有最終權威性：繼承的 Git 變數無法替換成另一個儲存庫、index、object store、工作樹、ref namespace 或尋找策略。環境變數名稱會以不區分大小寫的方式隔離，包括重複項目，同時不會修改父行程。如果 partial clone 缺少 tree 掃描需要的物件，命令會離線失敗，而不會聯絡 promisor remote。

Tree 掃描會刻意遵循所選儲存庫中儲存的一般 `refs/replace/` 替換參照，但會忽略繼承的替換控制。僅存在於 receive-hook quarantine 中的物件不屬於 `v0.0.1` 以 Git 為基礎的契約範圍；請在物件提升後執行，或使用 `--stdin0` 提供路徑。確切的子行程環境策略請參閱 [ADR 0003](docs/decisions/0003-isolate-repository-local-git-environment.md)，儲存庫範圍 plumbing 決策請參閱 [ADR 0004](docs/decisions/0004-make-git-backed-scans-repository-wide.md)。

## 輸出格式

預設格式是文字。JSON 與 SARIF 2.1.0 具有決定性，適合自動化處理。

```bash
git-path-audit scan --format json > git-path-audit.json
git-path-audit scan --tree HEAD --format sarif > git-path-audit.sarif
```

機器可讀報告透過 `raw_path_base64` 無損保留每一條路徑。有效的 UTF-8 路徑也可能出現在方便使用的 `path` 欄位中，而 `display_path` 一律會為顯示而安全逸出。報告不包含時間戳記、本機儲存庫絕對路徑、隨機識別碼、原始控制位元組或 ANSI 序列。

### 結束碼

| 結束碼 | 含義 |
|---:|---|
| `0` | 掃描完成且沒有 error 等級的檢測項目；未設定 `--strict` 時允許 warning；只有 note 的報告仍視為成功 |
| `1` | 至少存在一個 error 等級的檢測項目，或在 `--strict` 下至少存在一個 warning |
| `2` | 呼叫無效、Git/輸入來源失敗、輸入格式錯誤或報告/寫入失敗 |

在 CI 中需要讓 warning 也阻擋變更時，請使用 strict 模式：

```bash
git-path-audit scan --strict
```

## GitHub Actions

最小化檢查可以安裝固定版本，然後稽核已簽出的 index：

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

若要接入 GitHub code scanning，請產生 SARIF，並使用符合儲存庫權限設定的 GitHub `upload-sarif` action 上傳。

## 安全性與決定性

路徑名稱會被視為不受信任的位元組輸入。

- 直接呼叫 Git，絕不透過 shell。
- 不會把儲存庫檔案與 blob 當作掃描輸入讀取。
- 絕不重新命名、正規化、刪除或修改被稽核的路徑。
- 原始位元組會獨立於 Unicode 解讀方式保留。
- ANSI 控制字元、換行、無效位元組、bidi 控制字元與部分不可見字元會在顯示邊界逸出。
- JSON 與 SARIF 使用 base64 與決定性排序保留原始路徑身分。
- 在 `v0.0.1` 行為契約中，Unicode 正規化與完整大小寫摺疊行為固定為 **Unicode 15.0.0**。
- Git 取消與 deadline 失敗會產生操作錯誤結束碼 `2`，stdout 不輸出報告，stderr 僅輸出一行有長度上限且安全編碼的診斷。

安全回報流程與安全邊界請參閱 [SECURITY.md](SECURITY.md)，實作細節請參閱 [ARCHITECTURE.md](docs/ARCHITECTURE.md)。

## 範圍與限制

`git-path-audit` 實作的是保守的可攜性模型。它不是 APFS、HFS+、NTFS、FAT、SMB、所有地區設定，或建立在這些檔案系統之上的所有 API 的精確模擬器。

版本 `0.0.1` 刻意不提供下列功能：

- 精確的 NTFS 8.3 別名行為，或與 Git `core.protectNTFS` 完全等價的行為；
- 精確的 HFS 保護行為；
- 路徑長度政策；
- 模糊同形字或混合文字系統偵測；
- 未追蹤檔案或檔案內容掃描；
- 基準線、抑制規則或儲存庫設定；
- 自動重新命名或修正操作；
- 限定於子樹的 Git 掃描（傳入子目錄仍會選取完整儲存庫）；
- 依賴尚未提升的 quarantine 物件的 receive-hook 掃描；
- 繼承的 Git ref namespace，或跨檔案系統邊界的非預設儲存庫尋找（請改為傳入儲存庫根目錄）。

乾淨的結果只表示沒有路徑違反目前版本已記錄的規則，並不保證每個檔案系統都能接受每一次簽出。

## 文件

以下詳細技術文件目前以英文提供。

- [產品規格](docs/PRODUCT_SPEC.md)
- [規則目錄](docs/RULE_CATALOG.md)
- [架構](docs/ARCHITECTURE.md)
- [Unicode 版本決策](docs/decisions/0001-freeze-unicode-15.md)
- [JSON 說明 URI 決策](docs/decisions/0002-add-json-finding-help-uri.md)
- [Git 環境隔離決策](docs/decisions/0003-isolate-repository-local-git-environment.md)
- [儲存庫完整範圍 Git 輸入來源決策](docs/decisions/0004-make-git-backed-scans-repository-wide.md)
- [貢獻指南](CONTRIBUTING.md)
- [安全政策](SECURITY.md)
- [變更記錄](CHANGELOG.md)

## 貢獻

歡迎提交 bug 回報與範圍明確的 pull request。路徑處理與安全高度相關，因此對於無法在所有主機上安全表示的檔名，行為變更應包含使用原始 NUL 分隔 fixture 的回歸測試。

提交變更前請閱讀 [CONTRIBUTING.md](CONTRIBUTING.md)。對於可被利用的路徑 payload，請使用 GitHub 的 private vulnerability reporting，而不是公開 issue。

## 授權條款

[MIT](LICENSE) © 2026 bunta-expert
