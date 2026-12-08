package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"

	"github.com/cyb3rh0lic/zerogate/pkg/protocol"
	"github.com/songgao/water"
)

func main() {
	// 사내 보호 대역 CIDR 파싱 (이 대역으로 가는 유니캐스트만 터널링)
	_, protectedNet, _ := net.ParseCIDR("10.100.0.0/24")

	// TLS 클라이언트 설정 (자체 서명 CA 신뢰 등록)
	caCert, err := os.ReadFile("certs/server.crt")
	if err != nil {
		log.Fatalf("CA 인증서 읽기 실패: %v", err)
	}
	caPool := x509.NewCertPool()
	caPool.AppendCertsFromPEM(caCert)

	tlsConfig := &tls.Config{
		RootCAs:    caPool,
		MinVersion: tls.VersionTLS13,
	}

	// Lima VM에서 맥북 호스트로 연결 (포트포워딩 경유)
	gatewayAddr := "host.lima.internal:8443"
	conn, err := tls.Dial("tcp", gatewayAddr, tlsConfig)
	if err != nil {
		log.Fatalf("게이트웨이 TLS 연결 실패 (%s): %v", gatewayAddr, err)
	}
	defer conn.Close()
	log.Printf("[ZeroGate Client] 게이트웨이 TLS 1.3 터널 연결 성공 (%s)", gatewayAddr)

	// TUN 인터페이스 생성 및 IP 할당
	config := water.Config{DeviceType: water.TUN}
	config.Name = "zg0"

	iface, err := water.New(config)
	if err != nil {
		log.Fatalf("TUN 생성 실패: %v", err)
	}
	defer iface.Close()

	if err := setupInterface(iface.Name(), "10.100.0.2/24"); err != nil {
		log.Fatalf("인터페이스 설정 실패: %v", err)
	}
	log.Printf("[ZeroGate Client] %s 준비 완료. 보호 대역(%s) 트래픽 터널링 시작...", iface.Name(), protectedNet)

	// 역방향 수신 고루틴
	go func() {
		for {
			replyPacket, err := protocol.ReadFrame(conn)
			if err != nil {
				log.Printf("[ZeroGate Client] 터널 응답 수신 종료: %v", err)
				return
			}
			// 게이트웨이에서 돌아온 응답 IP 패킷을 TUN 인터페이스(커널)에 주입
			if _, err := iface.Write(replyPacket); err != nil {
				log.Printf("[ZeroGate Client] TUN 쓰기 오류: %v", err)
			}
		}
	}()

	// 패킷 캡처 -> 필터링 -> TLS 프레임 전송 루프
	packet := make([]byte, 1500)
	for {
		n, err := iface.Read(packet)
		if err != nil {
			log.Printf("패킷 읽기 오류: %v", err)
			continue
		}

		if n >= 20 && (packet[0]>>4) == 4 {
			dstIP := net.IP(packet[16:20])

			// 보호 대역(10.100.0.0/24)이 아니면 드롭 (IGMP, mDNS 노이즈 차단)
			if !protectedNet.Contains(dstIP) {
				continue
			}

			if err := protocol.WriteFrame(conn, packet[:n]); err != nil {
				log.Printf("터널 전송 실패: %v", err)
				return
			}
			log.Printf("[Tunneled] %d bytes -> %s", n, dstIP)
		}
	}
}

func setupInterface(name, cidr string) error {
	if out, err := exec.Command("ip", "addr", "add", cidr, "dev", name).CombinedOutput(); err != nil {
		return fmt.Errorf("ip addr add 실패: %v (%s)", err, string(out))
	}
	if out, err := exec.Command("ip", "link", "set", "dev", name, "up").CombinedOutput(); err != nil {
		return fmt.Errorf("ip link set up 실패: %v (%s)", err, string(out))
	}
	return nil
}
