# ZeroGate Project Context & Agent Rules

## 1. Project Overview
- **Goal:** Go 기반 경량 ZTNA(Zero Trust Network Access) 게이트웨이 및 Linux TUN 클라이언트 데몬 구현 (포트폴리오용)
- **Core Stack:** Go, Linux TUN Interface (`songgao/water`), `gVisor/netstack` (유저스페이스 TCP/IP 스택), TLS 1.3 (mTLS), MariaDB, Kubernetes

## 2. Directory Structure (Monorepo)
- `cmd/client/`: Linux TUN 클라이언트 데몬 진입점
- `cmd/gateway/`: ZTNA 게이트웨이(Control Plane + Data Plane) 진입점
- `pkg/protocol/`: 공통 패킷 캡슐화/다중화(MUX) 및 제어 메시지 규격
- `pkg/tunnel/`: TUN 인터페이스 제어 및 `gVisor/netstack` 프록시 로직
- `pkg/policy/`: RBAC 및 단말 상태(Device Posture) 검증 엔진

## 3. Build & Test Environment (CRITICAL)
- **Host OS:** macOS (Apple Silicon M2, 8GB RAM)
- **Target Execution Environment:** Lima 경량 Ubuntu VM 2대 (`client`, `gateway`)가 이미 실행 중임.
- **Cross-Compilation:** Linux 커널 기능(`/dev/net/tun`)은 macOS에서 직접 실행 불가하므로 반드시 `Makefile`을 통해 `GOOS=linux GOARCH=arm64`로 크로스 컴파일 후 `limactl shell`로 테스트할 것.
  - 빌드 명령: `make build`
  - 클라이언트 실행: `make run-client` (`limactl shell client sudo ...` 자동 호출)
  - 게이트웨이 실행: `make run-gateway` (`limactl shell gateway sudo ...` 자동 호출)

## 4. Engineering Standards
- 모든 동시성 코드는 `go test -race ./...`를 통과해야 함.
- 에러 처리 시 패킷 유실, MTU 단편화, 세션 단절 등 예외 상황을 명확히 로깅할 것.
