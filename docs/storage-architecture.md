# Storage Architecture (저장소 아키텍처)

## 목적
이 문서는 `traffic-guard`가 트래픽 누적 데이터와 실행 상태를 어떻게 저장/조회/이관(마이그레이션)하는지 설명합니다.
핵심 목표는 다음입니다.

- 저장소 구현을 바꿔도 애플리케이션 로직이 거의 바뀌지 않도록 추상화
- 런타임 플러그인 형태로 백엔드를 자동 등록
- 운영 중 백엔드 교체와 이관을 안전하게 처리
- 웹/데몬/CLI 경로에서 동일한 저장소 인터페이스를 재사용

## 시스템 구성 개요

```mermaid
flowchart TD
  A[cmd layer] -->|root pre-run| B[storage.SetBackendOptions]
  A -->|root pre-run| C[storage.SetBackend]
  C --> D[backend registry]

  A --> E[daemon.New/Run]
  A --> F[web.NewServer]
  A --> G[query command]
  A --> H[storage command]

  E --> I[TrafficRepository abstraction]
  F --> J[Server trafficLoader]
  G --> K[storage.LoadData]
  H --> L[migration/validate/rollback]

  I --> M[Backend interface]
  J --> M
  K --> M
  L --> M

  M --> N[jsonBackend]
  M --> O[journalBackend]
  M --> P[memoryBackend]
```

## 핵심 추상화: `storage.Backend`

`internal/storage/storage.go`와 `internal/storage/backend_registry.go` 에서 저장소 동작을 추상화합니다.

- `Backend` 인터페이스 (`LoadData`, `SaveRecord`, `SaveBaseline`, `SaveData`, `Validate`)
- 내부 전역 저장소 핸들러(`currentBackend()`)가 현재 선택된 백엔드를 관리하며, 공개 API(`LoadData`/`SaveRecord` 등)가 이를 통해 실제 구현을 호출
- 전역 API 예시
  - `storage.LoadData(dataFile)`
  - `storage.SaveRecord(dataFile, record, ...)`
  - `storage.ValidateDataFile(dataFile)`
  - `storage.SetBackend(name)`
  - `storage.RegisteredBackends()`

### 장점

- CLI/데몬/웹/테스트가 백엔드 타입을 직접 알지 않아도 됨
- 정책(어떤 백엔드 사용)은 초기 설정에서만 결정
- 테스트에서 fake/in-memory 백엔드를 사용하기 쉬움

## 백엔드 자동 등록(Plugin style)

`internal/storage/json_backend.go`, `journal_backend.go`, `memory_backend.go`는 각각의 `init()`에서 자기 자신을 레지스트리에 등록합니다.

```mermaid
sequenceDiagram
  participant App as 프로그램 시작
  participant Json as jsonBackend init()
  participant Journal as journalBackend init()
  participant Memory as memoryBackend init()
  participant Registry as backendRegistry

  App->>Registry: package init() import 시 RegisterBackend 호출
  Json->>Registry: RegisterBackend("json", ...)
  Journal->>Registry: RegisterBackend("journal", ...)
  Memory->>Registry: RegisterBackend("memory", ...)
  App->>Registry: SetBackend("--storage-backend")
```

`storage.RegisterBackend`는 중복 등록을 방지하고 nil factory를 거부합니다.

이 설계는 [ADR-0001](adr-0001-storage-backend-registry.md)을 기반으로 한다.

### 선택 순서

`cmd/root.go`의 `PersistentPreRunE`에서 다음이 수행됩니다.

1. CLI/환경변수에서 `journal-snapshot-threshold` 파싱 후 `SetBackendOptions`
2. `--storage-backend` 값으로 `SetBackend`

실행 중 다른 명령(daemon/web/query)을 통해 동일한 전역 API를 호출하면 현재 선택 백엔드를 사용합니다.

### 백엔드 기본값/검증

- 기본 백엔드는 `json`
- 유효하지 않은 이름이면 사용 가능한 목록과 함께 에러 반환
- 미리 등록되지 않은 백엔드는 `SetBackend` 실패

## 백엔드별 동작 특성

### `json` (`json_backend.go`)
- 트래픽 데이터는 단일 JSON 스냅샷 파일
- 마지막 상태 캐시 + 변경 시 파일 덮어쓰기
- 장점: 구조 단순, 디버깅 쉬움
- 단점: 빈번한 기록 시 파일 전체 쓰기 비용 발생

### `journal` (`journal_backend.go`)
- 스냅샷 JSON + journal sidecar(`*.journal`) append
- 일정 건수(`--journal-snapshot-threshold`) 누적 후 스냅샷으로 병합
- 장점: 다량 write에 유리
- 단점: 사이드카 존재 시 복구/이관 로직에 고려사항 존재

### `memory` (`memory_backend.go`)
- 프로세스 메모리 기반 임시 저장
- 테스트/임시 실행에 유리, 재시작 시 데이터 소실

## 저장소 API 호출 경로

### 데몬 경로

`cmd/daemon.go` 및 `internal/daemon/daemon.go`에서 측정 루프는 다음 순서로 동작합니다.

```mermaid
flowchart LR
  A[recordTraffic] --> B[ReadTxBytes by interface]
  B --> C[LoadData]
  C -->|first sample| D[SaveBaseline]
  C -->|subsequent| E[SaveRecord]
  E --> F[차후 threshold 계산]
  F --> G[executeActions if needed]
```

이때 Daemon은 내부에서 `TrafficRepository` 인터페이스를 사용하고, 기본 구현은 `storageTrafficRepository` 입니다.

### 웹 경로

`cmd/web.go`가 `web.NewServer`를 생성한 뒤, 백그라운드 데몬에서 갱신 시 `NotifyDataUpdate`를 호출하게 구성합니다.

- `TrafficDataLoader`(기본은 `storage.LoadData`)는 API 핸들러가 공통 조회용으로 사용
- `/api/traffic`, `/api/daily`, `/api/stats`, `/api/recent`는 모두 동일한 필터링/집계 유틸을 재사용

### migration/validate 경로

`cmd/storage.go`의 하위 명령(
`storage`, `storage validate`, `storage migrate`, `storage rollback`)은
직접 `storage` 패키지의 API를 호출합니다.

#### 마이그레이션 흐름

```mermaid
sequenceDiagram
  participant C as cli(storage migrate)
  participant MS as storage.MigrateDataWithOptions
  participant SB as source Backend
  participant TB as target Backend
  participant FM as MigrateData Flow

  C->>MS: source/backend + file + options
  MS->>SB: Validate + LoadData
  SB-->>MS: source artifact data
  MS->>MS: aggregate report (record/byte count)
  alt DryRun
    MS->>MS: skip write, return target Validation note
  else
    alt Backup
      MS->>MS: backupMigrationArtifacts(artifact scan + manifest)
    end
    MS->>TB: SaveData(targetFile)
    alt same path + backend changed
      MS->>SB: cleanupSourceArtifacts
    end
    MS->>TB: Validate(targetFile)
  end
```

## `migration`의 확장성 포인트

백엔드가 추가될 때 필요한 변경:

- `memory/json/journal` 처럼 `init()`에서 `RegisterBackend(name, description, factory)` 등록
- 구현체는 `Backend` 인터페이스를 반드시 구현
- 마이그레이션 시 sidecar, 보조 산출물 경로가 있는 백엔드라면 `ArtifactPathsProvider`를 구현하고
  `ArtifactPaths(dataFile) []string`을 노출
- 이관 후 원본 정리가 필요한 백엔드라면 `ArtifactCleanup`을 구현하고
  `CleanupArtifacts(dataFile) error`를 노출

이 요구사항 덕분에 `backendArtifactPathsFromBackend`는 이름 기반 switch를 벗어나 타입별 계약 호출을 사용합니다.

```go
// migration에서 백엔드별 추가 구현 의존성 제거
provider.ArtifactPaths(dataFile)
cleaner.CleanupArtifacts(dataFile)
```

## 사용/확장 체크리스트 (새 백엔드 추가)

1. `internal/storage` 아래 새 파일 추가
2. `type myBackend struct{}` + `var _ storage.Backend = (*myBackend)(nil)` 같은 정적 보장
3. 필수 메서드 구현
4. `init()`에서 고유 이름 등록
5. 마이그레이션 대상이면 `ArtifactPathsProvider`/`ArtifactCleanup` 선택 구현
6. `internal/storage/backend_test.go` 또는 신규 테스트로 등록/조회 검증
7. 필요시 백업/복구/검증 테스트 작성

## 권장 설정 값

- 기본 운영: `--storage-backend json`
- 잦은 저장/측정 환경: `--storage-backend journal --journal-snapshot-threshold <적정값>`
- 일시 테스트: `--storage-backend memory`

- `storage` 명령으로 현재 설정과 레지스트리를 점검할 수 있음
  - `./traffic-guard storage`
  - `./traffic-guard storage validate`
  - `./traffic-guard storage migrate ...`

## 참고: 파일 위치

- 추상화/레지스트리: `internal/storage/backend_registry.go`, `internal/storage/backend_options.go`
- 백엔드 구현: `json_backend.go`, `journal_backend.go`, `memory_backend.go`
- 마이그레이션: `internal/storage/migration.go`
- 유효성/요약/통계 헬퍼: `internal/storage/validation.go`, `internal/storage/stats.go`
- 호출 경로 정리: `cmd/root.go`, `cmd/storage.go`, `cmd/daemon.go`, `internal/daemon/dependencies.go`, `internal/web/server.go`
