<h1 align="center">git-path-audit</h1>

<p align="center">
  <strong>Windows, macOS, Linux에서 충돌하거나 의미가 달라지거나 체크아웃에 실패하는 Git 경로를 찾아냅니다.</strong>
</p>

<p align="center">
  <a href="README.md">English</a> ·
  <strong>한국어</strong> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="README.zh-TW.md">繁體中文</a> ·
  <a href="README.ja.md">日本語</a>
</p>

<p align="center">
  <a href="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/bunta-expert/git-path-audit/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/bunta-expert/git-path-audit"><img alt="Go 레퍼런스" src="https://pkg.go.dev/badge/github.com/bunta-expert/git-path-audit.svg"></a>
  <a href="LICENSE"><img alt="라이선스: MIT" src="https://img.shields.io/badge/license-MIT-blue.svg"></a>
</p>

> 이 문서는 영어 [README.md](README.md)의 한국어 번역본입니다. 영어 문서가 최신 기준 문서이며, 명령어·규칙 ID·실제 CLI 출력은 인터페이스와의 일치를 위해 원문 그대로 유지합니다.

`git-path-audit`는 Git에 저장된 경로 이름을 검사하는 읽기 전용 명령줄 감사 도구입니다. 다른 기여자를 당황하게 하거나 리뷰어를 오도하기 전에 크로스플랫폼 체크아웃 위험, 유니코드 모호성, Windows 비호환 이름, 보이지 않는 서식 문자를 찾아냅니다.

Git 메타데이터를 기준 데이터로 사용합니다. 작업 트리를 순회하거나 파일 내용을 읽거나, 파일 이름을 바꾸거나, 저장소를 수정하지 **않습니다**.

## 왜 필요한가요?

Git은 현재 파일시스템이 안전하게 표현할 수 없는 경로 이름도 저장할 수 있습니다. 한 컴퓨터에서는 정상인 저장소가 다른 컴퓨터에서는 실패하거나, 경로가 조용히 충돌할 수 있습니다.

대표적인 예시는 다음과 같습니다.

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

검사는 안정적인 규칙 ID와 안전하게 이스케이프된 경로로 문제를 보고합니다.

```text
ERROR GPA102 unicode-normalization-collision: "docs/한글.md" — paths collide after Unicode NFC and NFD normalization related=["docs/한글.md"]
ERROR GPA103 ascii-case-collision: "src/Foo.ts" — paths collide after ASCII-only case folding related=["src/foo.ts"]
ERROR GPA203 windows-reserved-device-name: "assets/CON.txt" — path contains 1 Windows reserved device-name occurrence(s)
WARNING GPA105 bidi-control: "review/ab\u{202E}cd.txt" — path contains U+202E RIGHT-TO-LEFT OVERRIDE
Scanned 6 unique path(s): 3 error(s), 1 warning(s), 0 note(s).
```

_위 예시는 간략화되어 있습니다. 실제 진단에는 구성요소 상세 정보와 규칙 도움말 URI도 포함됩니다._

## 검사 항목

| 영역 | 예시 | 규칙 |
|---|---|---|
| 원시 경로 유효성 | 잘못된 UTF-8, 비어 있거나 경로 순회와 유사한 구성요소 | `GPA001`–`GPA002` |
| 유니코드 정규화 | NFC가 아닌 이름, NFC/NFD 충돌 | `GPA101`–`GPA102` |
| 대소문자 이식성 | ASCII 대소문자 충돌, 휴리스틱 유니코드 전체 대소문자 폴딩 충돌 | `GPA103`–`GPA104` |
| 리뷰 안전성 | 양방향 제어 문자와 일부 보이지 않는 서식 문자 | `GPA105`–`GPA106` |
| Windows 호환성 | 금지 문자, 제어 문자, 장치 이름, 끝의 점/공백, 제한된 canonical 충돌 | `GPA201`–`GPA205` |

정확한 조건, 심각도, 알려진 절충점은 [규칙 카탈로그](docs/RULE_CATALOG.md)에 문서화되어 있습니다.

## 설치

### 요구 사항

- 설치 또는 빌드: **Go 1.25 이상**
- index, staged, tree 검사: **Git 2.45 이상**

`--stdin0`은 Git을 호출하지 않으므로 Git이 설치되어 있지 않아도 사용할 수 있습니다.

태그가 지정된 릴리스를 설치합니다.

```bash
go install github.com/bunta-expert/git-path-audit/cmd/git-path-audit@v0.0.1
```

POSIX 셸에서는 Go 바이너리 디렉터리가 `PATH`에 포함되어 있는지 확인합니다.

```bash
export PATH="$(go env GOPATH)/bin:$PATH"
```

실행 파일 이름이 `git-path-audit`이므로 Git은 이를 서브커맨드로 인식할 수 있습니다.

```bash
git path-audit scan
```

### 소스에서 빌드

POSIX 셸에서 소스로 빌드하려면 다음 명령을 실행합니다.

```bash
git clone https://github.com/bunta-expert/git-path-audit.git
cd git-path-audit
go build -o git-path-audit ./cmd/git-path-audit
./git-path-audit scan
```

Windows에서도 같은 `go build` 패키지 인자를 사용하고, 생성된 `git-path-audit.exe`를 실행하면 됩니다.

## 사용법

기본 입력 소스는 현재 저장소의 index입니다.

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

### 합성 경로와 체크아웃할 수 없는 경로

`--stdin0`은 NUL로 구분된 원시 경로 레코드를 받습니다. 테스트나 호스트 파일시스템에서 실제로 만들 수 없는 이름을 검사할 때 유용합니다. POSIX 셸에서는 다음과 같이 실행합니다.

```bash
printf 'src/Foo.ts\0src/foo.ts\0' | git-path-audit scan --stdin0
```

마지막 레코드가 비어 있지 않다면 끝의 NUL은 생략할 수 있습니다.

## 입력 소스 모드

한 번에 정확히 하나의 입력 소스 모드만 활성화할 수 있습니다.

| 모드 | 실행 방법 | 입력 |
|---|---|---|
| Index | `git-path-audit scan` | 선택한 저장소의 전체 index에서 추적되는 모든 경로 |
| Staged | `git-path-audit scan --staged` | 저장소 전체의 staged `A/C/M/R` 대상 경로. 삭제된 경로는 제외 |
| Tree | `git-path-audit scan --tree <revision>` | 검증된 Git tree-ish의 모든 재귀 경로 |
| stdin0 | `git-path-audit scan --stdin0` | 표준 입력으로 전달되는 임의의 NUL 구분 원시 경로 바이트 |

### 저장소 전체 범위

모든 Git 기반 모드에서 저장소 인자는 선택한 작업 트리의 루트일 수도 있고, 같은 파일시스템에서 Git이 찾을 수 있는 임의의 하위 경로일 수도 있습니다. 두 형태 모두 지정한 디렉터리나 현재 디렉터리만이 아니라 선택한 저장소 전체를 검사하며, 모든 원시 경로는 저장소 루트를 기준으로 표시됩니다. 예를 들어 다음 두 명령은 같은 index를 선택하고 같은 결과를 생성합니다.

```bash
git-path-audit scan /work/project
git-path-audit scan /work/project/packages/widget
```

따라서 `packages/widget`에서 실행해도 루트 수준의 진단 항목이 보고되며, 그 안의 경로는 `file.go`나 `../`가 포함된 형태가 아니라 항상 `packages/widget/file.go`로 출력됩니다. 저장소 또는 사용자 설정에 `diff.relative`가 있어도 staged 검사는 이 계약을 강제하므로, 하위 경로 밖의 경로가 제외되거나 이름이 다시 쓰이지 않습니다. Tree 검사도 선택한 tree 전체를 열거합니다.

버전 `0.0.1`에는 하위 트리 전용 검사 모드가 없습니다. 하위 경로를 넘겨도 더 좁은 범위가 아니라 저장소를 선택합니다. Git의 기본 탐색은 파일시스템 마운트 경계를 넘지 않으므로 하위 경로가 다른 파일시스템에 있다면 작업 트리 루트를 직접 전달하세요. `--stdin0`은 영향을 받지 않습니다. 전달된 원시 경로 레코드를 그대로 받아들이며 저장소 인자가 없고 Git 탐색도 수행하지 않습니다.

Git 기반 검사는 Git을 직접 호출하고, 저장소 fsmonitor 훅과 optional lock을 비활성화하며, 지연 객체 가져오기를 막고, NUL로 구분된 plumbing 출력을 사용합니다. 저장소 인자가 최종 권한을 가집니다. 상속된 Git 변수는 다른 저장소, index, object store, 작업 트리, ref namespace 또는 탐색 정책으로 바꿀 수 없습니다. 환경변수 이름은 중복을 포함해 대소문자를 구분하지 않고 격리되며 부모 프로세스는 변경되지 않습니다. Partial clone에서 tree 검사에 필요한 객체가 없다면 promisor remote에 접속하지 않고 오프라인으로 실패합니다.

Tree 검사는 선택한 저장소에 저장된 일반 `refs/replace/` 대체 참조는 의도적으로 따르지만, 상속된 replacement 제어는 무시합니다. receive-hook quarantine에만 존재하는 객체는 `v0.0.1` Git 기반 계약의 범위 밖입니다. 객체가 승격된 뒤 실행하거나 `--stdin0`으로 경로를 전달하세요. 정확한 자식 프로세스 환경 정책은 [ADR 0003](docs/decisions/0003-isolate-repository-local-git-environment.md), 저장소 범위 plumbing 결정은 [ADR 0004](docs/decisions/0004-make-git-backed-scans-repository-wide.md)를 참고하세요.

## 출력 형식

기본 형식은 텍스트입니다. JSON과 SARIF 2.1.0은 결정적으로 생성되며 자동화에 적합합니다.

```bash
git-path-audit scan --format json > git-path-audit.json
git-path-audit scan --tree HEAD --format sarif > git-path-audit.sarif
```

기계 판독용 보고서는 모든 경로를 `raw_path_base64`로 손실 없이 보존합니다. 유효한 UTF-8 경로는 편의용 `path` 필드에도 나타날 수 있으며, `display_path`는 표시를 위해 항상 안전하게 이스케이프됩니다. 보고서에는 타임스탬프, 로컬 저장소의 절대 경로, 무작위 식별자, 원시 제어 바이트 또는 ANSI 시퀀스가 포함되지 않습니다.

### 종료 코드

| 종료 코드 | 의미 |
|---:|---|
| `0` | 오류 진단 없이 검사 완료. `--strict`가 없으면 경고는 허용되며 참고(note) 항목만 있는 보고서도 성공 |
| `1` | 오류 진단이 하나 이상 있거나, `--strict`에서 경고가 하나 이상 있음 |
| `2` | 잘못된 실행, Git/입력 소스 실패, 잘못된 입력, 보고서/쓰기 실패 |

CI에서 경고도 변경을 차단해야 한다면 strict 모드를 사용하세요.

```bash
git-path-audit scan --strict
```

## GitHub Actions

최소한의 검사는 고정된 릴리스를 설치한 뒤 체크아웃된 index를 감사할 수 있습니다.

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

GitHub code scanning으로 가져오려면 SARIF를 생성하고 저장소에 맞는 권한으로 GitHub의 `upload-sarif` 액션을 사용하세요.

## 안전성과 결정성

경로 이름은 신뢰할 수 없는 바이트 입력으로 취급합니다.

- Git은 셸을 거치지 않고 직접 실행합니다.
- 저장소 파일과 blob은 검사 입력으로 읽지 않습니다.
- 감사 대상 경로를 이름 변경, 정규화, 삭제 또는 수정하지 않습니다.
- 원시 바이트는 유니코드 해석과 독립적으로 보존합니다.
- ANSI 제어 문자, 줄바꿈, 잘못된 바이트, bidi 제어 문자, 일부 보이지 않는 문자는 표시 경계에서 이스케이프됩니다.
- JSON과 SARIF는 base64와 결정적 정렬로 원시 경로 식별성을 보존합니다.
- 유니코드 정규화와 전체 대소문자 폴딩 동작은 `v0.0.1` 동작 계약에서 **Unicode 15.0.0**으로 고정됩니다.
- Git 취소와 deadline 실패는 종료 코드 `2`, 비어 있는 stdout, 하나의 길이 제한·안전 인코딩된 stderr 줄을 생성합니다.

보안 신고 절차와 경계는 [SECURITY.md](SECURITY.md), 구현 상세는 [ARCHITECTURE.md](docs/ARCHITECTURE.md)를 참고하세요.

## 범위와 제한 사항

`git-path-audit`는 보수적인 이식성 모델을 구현합니다. APFS, HFS+, NTFS, FAT, SMB, 모든 로캘, 또는 그 파일시스템 위의 모든 API를 정확히 에뮬레이션하지는 않습니다.

버전 `0.0.1`은 의도적으로 다음 기능을 제공하지 않습니다.

- 정확한 NTFS 8.3 alias 또는 Git `core.protectNTFS` 동등 동작
- 정확한 HFS 보호 동작
- 경로 길이 정책
- 퍼지 동형 문자 또는 혼합 스크립트 감지
- 추적되지 않은 파일 또는 파일 내용 검사
- 베이스라인, 억제 규칙 또는 저장소 설정
- 자동 이름 변경 또는 수정 작업
- 하위 트리로 제한된 Git 기반 검사(하위 경로도 여전히 전체 저장소를 선택)
- 아직 승격되지 않은 quarantine 객체에 의존하는 receive-hook 검사
- 상속된 Git ref namespace 또는 파일시스템 경계를 넘는 비기본 저장소 탐색(대신 저장소 루트를 전달)

깨끗한 결과는 어떤 경로도 이 버전의 문서화된 규칙을 위반하지 않았다는 뜻일 뿐, 모든 파일시스템에서 모든 체크아웃이 가능하다는 보장은 아닙니다.

## 문서

아래의 상세 기술 문서는 현재 영어로 제공됩니다.

- [제품 명세](docs/PRODUCT_SPEC.md)
- [규칙 카탈로그](docs/RULE_CATALOG.md)
- [아키텍처](docs/ARCHITECTURE.md)
- [유니코드 버전 결정](docs/decisions/0001-freeze-unicode-15.md)
- [JSON 도움말 URI 결정](docs/decisions/0002-add-json-finding-help-uri.md)
- [Git 환경 격리 결정](docs/decisions/0003-isolate-repository-local-git-environment.md)
- [저장소 전체 Git 입력 소스 결정](docs/decisions/0004-make-git-backed-scans-repository-wide.md)
- [기여 가이드](CONTRIBUTING.md)
- [보안 정책](SECURITY.md)
- [변경 기록](CHANGELOG.md)

## 기여

버그 신고와 범위가 명확한 pull request를 환영합니다. 경로 처리는 보안에 민감하므로, 모든 호스트에서 안전하게 표현할 수 없는 파일 이름에 대한 동작 변경에는 원시 NUL 구분 fixture를 사용하는 회귀 테스트를 포함해야 합니다.

변경을 제출하기 전에 [CONTRIBUTING.md](CONTRIBUTING.md)를 읽어 주세요. 악용 가능한 경로 페이로드는 공개 issue 대신 GitHub의 private vulnerability reporting으로 신고해 주세요.

## 라이선스

[MIT](LICENSE) © 2026 bunta-expert
