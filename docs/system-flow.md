# Runtime Behavior (Runtime Behavior)

이 문서는 실행 흐름을 기준으로 `traffic-guard`의 동작을 정리합니다.

## 전체 처리 흐름

```mermaid
flowchart TB
  User((User)) --> CLI[Cobra CLI]
  CLI -->|PreRunE| ROOT[cmd/root.go]
  ROOT --> CFG[Load config (flags/env)]
  CFG --> CFG2[storage.SetBackendOptions]
  CFG2 --> CFG3[storage.SetBackend]

  CLI --> DAEMON[daemon command]
  CLI --> WEB[web command]
  CLI --> QUERY[query command]
  CLI --> STORAGE[storage command]

  CFG3 --> DAEMON
  CFG3 --> WEB
  CFG3 --> QUERY
  CFG3 --> STORAGE

  subgraph DAEMON["Daemon Runtime"]
    DAEMON --> REC[recordTraffic ticker loop]
    REC --> READ[monitor.InterfaceStatsReader]
    READ --> LOAD[TrafficRepository.LoadData]
    LOAD -->|first| BASE[SaveBaseline]
    LOAD -->|repeat| DELTA[delta 계산]
    DELTA --> SAVE[SaveRecord]
    SAVE --> THRESH[checkThresholdFromBytes]
    THRESH --> ACTION[ActionExecutor.ExecuteActions]
    ACTION --> WS[NotifyDataUpdate]
  end

  subgraph WEB["Web Runtime"]
    WEB --> WSHTTP[web server]
    WSHTTP --> API[getStats/getTraffic/getDaily/getRecent]
    API --> STORAGELOAD[TrafficDataLoader.LoadData]
    WSHTTP --> WS_SERVER[/ws 연결]
    WS --> WS_SERVER
  end

  QUERY --> QLOAD[storage.LoadData]
  QLOAD --> AGG[SummarizeRecordsForInterface]
  AGG --> OUT[stdout]

  STORAGE --> VALIDATE[storage validate/migrate/rollback]
  VALIDATE --> MIGRATE[storage.MigrateDataWithOptions]
```

## 데몬 수집 경로

```mermaid
sequenceDiagram
  participant Ticker as daemon ticker
  participant Reader as monitor reader
  participant Repo as TrafficRepository
  participant Check as Threshold checker
  participant Action as Action executor

  Ticker->>Reader: ReadTxBytes(iface)
  Reader-->>Ticker: current system bytes
  Ticker->>Repo: LoadData(dataFile)
  Repo-->>Ticker: 이전 측정값
  alt first sample
    Ticker->>Repo: SaveBaseline(current, now)
  else normal sample
    Ticker->>Ticker: delta = current - last
    Ticker->>Repo: SaveRecord({delta, iface, time})
    Ticker->>Check: checkThresholdUsingData(data, record, delta)
    Check->>Repo: LoadData (or cached data)
    Check-->>Action: ExecuteActions when ratio >= threshold
  end
```

### 임계치 계산 규칙

임계치 조건은 현재 월(월초 ~ 현재) 누적량 기준입니다.

- `volume`(월 최대치)가 없거나 `threshold`가 0이면 알림/액션은 비활성
- 현재 월 누적량이 `threshold * volume` 이상이면 액션은 1회 실행
- 월이 바뀌면 재실행 플래그(`actionsExecuted`)가 초기화되어 다음 달 동작 가능

## 웹 갱신 경로

```mermaid
flowchart LR
  A[daemon.saveRecord] -->|NotifyDataUpdate| B[server.wsBroadcast channel]
  B --> C[WebSocket notify message]
  C --> D[브라우저 수신]
  D --> E[차트/요약 API 재조회]
  E --> F[API 핸들러]
  F --> G[storage.LoadData]
  G --> H[filter/aggregate 헬퍼]
```

API는 동일한 저장소 조회 계약을 사용해 캐시/파일 포맷 차이(`json`/`journal`/`memory`)를 호출측에서 숨깁니다.

## Query 경로

- `storage.LoadData` 후
  - 인터페이스별 필터 (`FilterRecordsByInterface*`)
  - 구간별 합계 (`SummarizeRecordsForInterface`)
  - 월 누적값, 오늘 누적값, 총 레코드 수 계산

`query --month`는 월 누적만 출력하고, 기본 모드는 레코드 리스트 + 누적 통계도 함께 출력합니다.

## 저장/이관 경로

```mermaid
flowchart TD
  CMD[storage migrate] --> MRN[storage.MigrateDataWithOptions]
  MRN --> SRC[Source Backend]
  SRC --> SRC_LOAD[LoadData]
  MRN --> DST[Target Backend]
  DST --> TGT_SAVE[SaveData]

  SRC --> SRC_ART[backend artifact paths]
  DST --> TGT_ART[target artifact paths]
  SRC_ART --> BACKUP[optional backup artifacts + manifest]
  TGT_ART --> BACKUP
  TGT_SAVE --> VAL[Target Validate]
```

`backendArtifactPathsFromBackend`는 기본 `dataFile`에서 시작하고, 백엔드별로 추가 산출물(예: journal sidecar)을 계약으로 노출하도록 구성되어 있습니다.

## 확장 포인트

- 새 저장소 백엔드 추가
  - `init()`에서 `RegisterBackend` 호출
  - `Backend` 인터페이스 구현
- 필요 시 `ArtifactPathsProvider`/`ArtifactCleanup` 구현
- 웹 통계 계산 재사용
  - 인터페이스별 집계는 `internal/storage/stats.go`의 공통 함수에 집중

## 관련 문서

- [Storage Architecture](storage-architecture.md)
