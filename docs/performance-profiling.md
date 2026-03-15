# 성능·메모리 프로파일링

`traffic-guard`는 긴 실행 구간을 가진 데몬/웹 모드에서 아래 방식으로 프로파일링할 수 있습니다.

## Runtime pprof

모든 명령에서 공통 플래그를 사용해 pprof 엔드포인트를 노출할 수 있습니다.

```bash
TRAFFIC_PPROF=127.0.0.1:6060 ./traffic-guard web
```

실행 후 브라우저 또는 `go tool pprof`로 수집합니다.

```bash
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30
go tool pprof http://127.0.0.1:6060/debug/pprof/heap
go tool pprof http://127.0.0.1:6060/debug/pprof/allocs
```

## 빠른 성능 점검 흐름

1. `--pprof`를 켠 뒤 실행 부하가 발생하는 명령(예: 웹 모니터링 + compaction 구간)에서 profile 획득
2. `top`, `web` 명령으로 CPU/메모리 hotspot 확인
3. `storage` 백엔드 compaction, JSON 직렬화, 웹 템플릿 렌더링 지점을 우선 점검

## 번역 리소스 프로파일링 대상

- i18n 키 조회는 번들 맵을 직접 조회하고 캐시된 값만 사용하므로 오버헤드가 낮고, 주기적 로딩은 초기 1회입니다.
- 다국어 리소스가 많아질 경우 `TRAFFIC_LOCALES_DIR` 오버레이 방식은 추가 파일 로딩 비용이 초기 구동 시 1회만 발생합니다.
