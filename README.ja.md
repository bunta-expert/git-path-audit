<h1 align="center">git-path-audit</h1>

<p align="center">
  <strong>Windows、macOS、Linux 間で衝突する、意味が変わる、またはチェックアウトできない Git パスを検出します。</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <a href="README.ko.md">한국어</a> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <strong>日本語</strong>
</p>

<p align="center">
  <a href="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/bunta-expert/git-path-audit"><img alt="Go リファレンス" src="https://pkg.go.dev/badge/github.com/bunta-expert/git-path-audit.svg"></a>
  <a href="LICENSE"><img alt="ライセンス: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

> この文書は英語版 [README.md](README.md) の日本語訳です。英語版が最新かつ基準となる文書です。コマンド、ルール ID、実際の CLI 出力はインターフェースとの一致を保つため原文のまま掲載しています。

`git-path-audit` は、Git に保存されたパス名を検査する読み取り専用のコマンドライン監査ツールです。別のコントリビューターが問題に直面したり、レビュー担当者が誤解したりする前に、クロスプラットフォームのチェックアウト上の危険、Unicode の曖昧さ、Windows で扱えない名前、不可視の書式文字を検出します。

Git メタデータを信頼できる情報源として使用します。作業ツリーの走査、ファイル内容の読み取り、ファイル名の変更、リポジトリの変更は**行いません**。

## なぜ必要なのか

Git は、現在のファイルシステムでは安全に表現できないパス名も保存できます。あるマシンでは正常に動作するリポジトリが、別のマシンでは失敗したり、異なるパスが気付かないうちに衝突したりすることがあります。

代表的な例を示します。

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

スキャン結果は、安定したルール ID と安全にエスケープされたパスで報告されます。

```text
ERROR GPA102 unicode-normalization-collision: "docs/한글.md" — paths collide after Unicode NFC and NFD normalization related=["docs/한글.md"]
ERROR GPA103 ascii-case-collision: "src/Foo.ts" — paths collide after ASCII-only case folding related=["src/foo.ts"]
ERROR GPA203 windows-reserved-device-name: "assets/CON.txt" — path contains 1 Windows reserved device-name occurrence(s)
WARNING GPA105 bidi-control: "review/ab\u{202E}cd.txt" — path contains U+202E RIGHT-TO-LEFT OVERRIDE
Scanned 6 unique path(s): 3 error(s), 1 warning(s), 0 note(s).
```

_上の例は簡略化されています。実際の診断には、パスコンポーネントの詳細とルールのヘルプ URI も含まれます。_

## 検査項目

| 分野 | 例 | ルール |
|---|---|---|
| 生のパスの妥当性 | 不正な UTF-8、空またはパストラバーサルに似たコンポーネント | `GPA001`–`GPA002` |
| Unicode 正規化 | NFC ではない名前、NFC/NFD 衝突 | `GPA101`–`GPA102` |
| 大文字・小文字の移植性 | ASCII の大文字・小文字衝突、ヒューリスティックな Unicode 完全ケースフォールド衝突 | `GPA103`–`GPA104` |
| レビューの安全性 | 双方向テキスト制御文字と一部の不可視書式文字 | `GPA105`–`GPA106` |
| Windows 互換性 | 禁止文字、制御文字、デバイス名、末尾のドット/空白、限定的な正規形衝突 | `GPA201`–`GPA205` |

正確な条件、重大度、既知のトレードオフは[ルールカタログ](docs/RULE_CATALOG.md)に記載されています。

## インストール

### 要件

- インストールまたはビルド: **Go 1.25 以降**
- index、staged、tree のスキャン: **Git 2.45 以降**

`--stdin0` は Git を呼び出さないため、Git がインストールされていない環境でも使用できます。

タグ付きリリースをインストールします。

```bash
go install github.com/bunta-expert/git-path-audit/cmd/git-path-audit@v0.0.1
```

POSIX シェルでは、Go のバイナリディレクトリが `PATH` に含まれていることを確認してください。

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

実行ファイル名が `git-path-audit` なので、Git はこれをサブコマンドとして検出できます。

```bash
git path-audit scan
```

### ソースからビルド

POSIX シェルでソースからビルドするには、次を実行します。

```bash
git clone https://github.com/bunta-expert/git-path-audit.git
cd git-path-audit
go build -o git-path-audit ./cmd/git-path-audit
./git-path-audit scan
```

Windows でも同じ `go build` のパッケージ引数を使用し、生成された `git-path-audit.exe` を実行してください。

## 使い方

デフォルトの入力ソースは、現在のリポジトリの index です。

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

### 合成パスとチェックアウトできないパス

`--stdin0` は、NUL で区切られた生のパスレコードを受け取ります。テストや、ホストのファイルシステム上では実体化できない名前の検査に便利です。POSIX シェルでは次のように実行します。

```bash
printf 'src/Foo.ts\0src/foo.ts\0' | git-path-audit scan --stdin0
```

最後のレコードが空でなければ、末尾の NUL は省略できます。

## 入力ソースモード

一度に有効にできる入力ソースモードは、必ず 1 つだけです。

| モード | 呼び出し | 入力 |
|---|---|---|
| Index | `git-path-audit scan` | 選択したリポジトリの完全な index にある、追跡対象の全パス |
| Staged | `git-path-audit scan --staged` | リポジトリ全体の staged `A/C/M/R` 宛先パス。削除されたパスは除外 |
| Tree | `git-path-audit scan --tree <revision>` | 検証済み Git tree-ish に含まれる全再帰パス |
| stdin0 | `git-path-audit scan --stdin0` | 標準入力から受け取る任意の NUL 区切り生パスバイト列 |

### リポジトリ全体のスコープ

すべての Git ベースモードで、リポジトリ引数には選択した作業ツリーのルート、または同一ファイルシステム上で Git が検出できる任意の子孫ディレクトリを指定できます。どちらも指定ディレクトリや現在のディレクトリだけでなく、選択したリポジトリ全体をスキャンします。すべての生パスはリポジトリルートからの相対パスとして出力されます。たとえば、次の 2 つのコマンドは同じ index を選択し、同じレポートを生成します。

```bash
git-path-audit scan /work/project
git-path-audit scan /work/project/packages/widget
```

そのため `packages/widget` から実行しても、ルート直下の検出項目は報告されます。また、そのディレクトリ内のパスは `file.go` や `../` を含む形式ではなく、必ず `packages/widget/file.go` として出力されます。リポジトリまたはユーザー設定で `diff.relative` が設定されていても、staged スキャンはこの契約を強制し、子孫ディレクトリ外のパスを除外したり、名前を書き換えたりできません。Tree スキャンも選択した tree 全体を列挙します。

バージョン `0.0.1` にはサブツリー限定スキャンモードがありません。子孫ディレクトリを渡す操作は、範囲を狭めるのではなくリポジトリを選択します。Git のデフォルトの探索はファイルシステムのマウント境界を越えないため、子孫ディレクトリが別のファイルシステム上にある場合は作業ツリーのルートを渡してください。`--stdin0` はこの影響を受けません。指定された生パスレコードをそのまま受け取り、リポジトリ引数も Git 探索も使用しません。

Git ベースのスキャンは Git を直接呼び出し、リポジトリの fsmonitor hook と optional lock を無効にし、遅延オブジェクト取得を禁止し、NUL 区切りの plumbing 出力を使用します。リポジトリ引数が最終的な権限を持ちます。継承された Git 変数によって、別のリポジトリ、index、object store、作業ツリー、ref namespace、探索ポリシーへ置き換えることはできません。環境変数名は重複も含めて大文字・小文字を区別せずに隔離され、親プロセスは変更されません。Partial clone で tree スキャンに必要なオブジェクトが欠けている場合、promisor remote へ接続せずオフラインで失敗します。

Tree スキャンは、選択したリポジトリに保存された通常の `refs/replace/` 置換参照を意図的に適用しますが、継承された置換制御は無視します。receive-hook quarantine にだけ存在するオブジェクトは `v0.0.1` の Git ベース契約の対象外です。オブジェクトの昇格後に実行するか、`--stdin0` でパスを渡してください。正確な子プロセス環境ポリシーは [ADR 0003](docs/decisions/0003-isolate-repository-local-git-environment.md)、リポジトリスコープの plumbing 設計は [ADR 0004](docs/decisions/0004-make-git-backed-scans-repository-wide.md) を参照してください。

## 出力形式

デフォルトはテキストです。JSON と SARIF 2.1.0 は決定的に生成され、自動化に適しています。

```bash
git-path-audit scan --format json > git-path-audit.json
git-path-audit scan --tree HEAD --format sarif > git-path-audit.sarif
```

機械可読レポートは、すべてのパスを `raw_path_base64` で損失なく保持します。有効な UTF-8 パスは便宜上の `path` フィールドにも含まれる場合があり、`display_path` は表示用に常に安全にエスケープされます。レポートにはタイムスタンプ、ローカルリポジトリの絶対パス、ランダム識別子、生の制御バイト、ANSI シーケンスは含まれません。

### 終了コード

| 終了コード | 意味 |
|---:|---|
| `0` | error レベルの検出項目なしでスキャン完了。`--strict` がなければ warning は許可され、note のみのレポートも成功 |
| `1` | error レベルの検出項目が 1 件以上ある、または `--strict` で warning が 1 件以上ある |
| `2` | 不正な呼び出し、Git/入力ソースの失敗、不正な入力、レポート/書き込みの失敗 |

CI で warning も変更をブロックすべき場合は strict モードを使用してください。

```bash
git-path-audit scan --strict
```

## GitHub Actions

最小構成のチェックでは、固定されたリリースをインストールし、チェックアウト済みの index を監査できます。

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

GitHub code scanning に取り込む場合は SARIF を生成し、リポジトリに適した権限で GitHub の `upload-sarif` action を使用してください。

## 安全性と決定性

パス名は信頼できないバイト入力として扱われます。

- Git はシェルを介さず直接実行されます。
- リポジトリのファイルや blob はスキャン入力として読み取られません。
- 監査対象パスの名前変更、正規化、削除、変更は行いません。
- 生のバイト列は Unicode 解釈とは独立して保持されます。
- ANSI 制御文字、改行、不正なバイト、bidi 制御文字、一部の不可視文字は表示境界でエスケープされます。
- JSON と SARIF は base64 と決定的な順序付けによって、生のパス識別情報を保持します。
- Unicode 正規化と完全ケースフォールドの動作は、`v0.0.1` の動作契約として **Unicode 15.0.0** に固定されています。
- Git のキャンセルおよび deadline エラーは、終了コード `2`、レポートを含まない stdout、長さ制限付きで安全にエンコードされた stderr 1 行を生成します。

セキュリティ報告手順と境界については [SECURITY.md](SECURITY.md)、実装の詳細については [ARCHITECTURE.md](docs/ARCHITECTURE.md) を参照してください。

## 対象範囲と制限

`git-path-audit` は保守的な移植性モデルを実装しています。APFS、HFS+、NTFS、FAT、SMB、すべてのロケール、またはそれらのファイルシステム上に構築されたすべての API を正確にエミュレートするものではありません。

バージョン `0.0.1` は、意図的に次の機能を提供しません。

- NTFS 8.3 エイリアスまたは Git `core.protectNTFS` と完全に同等の動作
- HFS 保護動作の正確な再現
- パス長ポリシー
- あいまいな同形異字または混在スクリプトの検出
- 未追跡ファイルまたはファイル内容のスキャン
- ベースライン、抑制、リポジトリ設定
- 自動的な名前変更または修正処理
- サブツリーに限定した Git ベーススキャン（子孫ディレクトリでもリポジトリ全体を選択）
- 昇格前の quarantine オブジェクトに依存する receive-hook スキャン
- 継承された Git ref namespace、またはファイルシステム境界を越える非デフォルトのリポジトリ探索（代わりにリポジトリルートを指定）

結果がクリーンであることは、このバージョンで文書化されたルールに違反するパスがなかったことだけを意味します。すべてのファイルシステムがすべてのチェックアウトを受け入れることを保証するものではありません。

## ドキュメント

以下の詳細な技術文書は現在英語で提供されています。

- [製品仕様](docs/PRODUCT_SPEC.md)
- [ルールカタログ](docs/RULE_CATALOG.md)
- [アーキテクチャ](docs/ARCHITECTURE.md)
- [Unicode バージョンの決定](docs/decisions/0001-freeze-unicode-15.md)
- [JSON ヘルプ URI の決定](docs/decisions/0002-add-json-finding-help-uri.md)
- [Git 環境分離の決定](docs/decisions/0003-isolate-repository-local-git-environment.md)
- [リポジトリ全体の Git 入力ソースに関する決定](docs/decisions/0004-make-git-backed-scans-repository-wide.md)
- [コントリビューションガイド](CONTRIBUTING.md)
- [セキュリティポリシー](SECURITY.md)
- [変更履歴](CHANGELOG.md)

## コントリビューション

バグ報告と、目的を絞った pull request を歓迎します。パス処理はセキュリティ上重要であるため、すべてのホストで安全に表現できないファイル名に関する動作変更には、生の NUL 区切り fixture を使用した回帰テストを含めてください。

変更を提出する前に [CONTRIBUTING.md](CONTRIBUTING.md) をお読みください。悪用可能なパス payload は、公開 issue ではなく GitHub の private vulnerability reporting から報告してください。

## ライセンス

[MIT](LICENSE) © 2026 bunta-expert
