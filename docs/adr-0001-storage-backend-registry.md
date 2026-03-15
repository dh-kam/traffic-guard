# ADR-0001: Storage Backend Plugin Registry

## Status
Accepted

## Context
`traffic-guard` started with a single JSON persistence implementation. 운영 요구가 커지며
`journal`(sidecar 기반) 및 `memory`(임시 실행) 백엔드를 추가해야 했고,
`migrate` 기능까지 포함해 백엔드별 동작 차이를 흡수할 구조가 필요해졌습니다.

목표는 다음과 같았습니다.

- CLI/데몬/웹이 특정 저장소 구현에 직접 결합되지 않도록 분리
- 런타임에서 설정값만으로 구현이 바뀌도록 구성
- 새로운 백엔드 추가 시 기존 코드를 최대한 건드리지 않도록 확장
- 이관( migrate )에서 백엔드별 산출물(예: journal sidecar)을 자연스럽게 반영

## Decision
다음 원칙으로 설계했습니다.

- 공통 저장 동작을 인터페이스로 추상화
  - `internal/storage.Backend` (`LoadData`, `SaveRecord`, `SaveBaseline`, `SaveData`, `Validate`)
- 전역 선택자 대신 레지스트리/팩토리 기반 선택
  - `RegisterBackend(name, description, factory)`
  - `SetBackend(name)`으로 실행시 백엔드 전환
- 각 백엔드는 `init()`에서 자기 자신을 등록
  - `json`, `journal`, `memory`
- 데몬/웹/쿼리 레이어는 `storage` 패키지의 상위 API만 사용
- 백엔드별 마이그레이션 확장 인터페이스를 분리 적용
  - `ArtifactPathsProvider.ArtifactPaths(dataFile) []string`
  - `ArtifactCleanup.CleanupArtifacts(dataFile) error`

```mermaid
flowchart LR
  A[cmd/root PersistentPreRunE] --> B[storage.SetBackendOptions]
  B --> C[storage.SetBackend]
  C --> D[registry current backend]
  D --> E[Backend interface]
  E --> F[json backend]
  E --> G[journal backend]
  E --> H[memory backend]
```

## Alternatives Considered

1. 하드코드 if/switch 분기 방식
   - 단점: 새 백엔드 추가 시 `storage` 핵심 경로 및 migration 분기 수정 필요
2. 빌드 태그 기반 정적 선택
   - 단점: 배포 조합 증가, 운영 중 전환 불가
3. 외부 플러그인 로더(dlopen/exec)
   - 단점: 보안/배포 복잡도 증가

현재 설계(레지스트리)는 적절한 복잡도에서 확장성/안정성 균형이 좋다.

## Consequences

- 장점
  - 모듈 간 결합도 감소
  - 테스트에서 저장소를 가짜/메모리로 쉽게 전환 가능
  - `cmd/storage`가 공개된 storage API만 사용
- 비용
  - 백엔드 초기화 순서/등록 타이밍에 대한 이해 필요 (package import side effect)
  - 이름 정규화/중복 등록 방어 로직이 필요

## Compliance Checklist

- 신규 백엔드 추가 시
  - `RegisterBackend` 등록
  - 필수 인터페이스 구현
  - 필요시 `ArtifactPathsProvider` / `ArtifactCleanup` 구현
  - 테스트/벤치마크에 등록 노출 케이스 추가

## Related Files

- [internal/storage/backend_registry.go](../internal/storage/backend_registry.go)
- [internal/storage/backend_options.go](../internal/storage/backend_options.go)
- [internal/storage/json_backend.go](../internal/storage/json_backend.go)
- [internal/storage/journal_backend.go](../internal/storage/journal_backend.go)
- [internal/storage/memory_backend.go](../internal/storage/memory_backend.go)
- [internal/storage/migration.go](../internal/storage/migration.go)
