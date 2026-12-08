package main

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net"
	"sync"

	"github.com/cyb3rh0lic/zerogate/pkg/protocol"
	"github.com/cyb3rh0lic/zerogate/pkg/tunnel"
)

func main() {
	cert, err := tls.LoadX509KeyPair("certs/server.crt", "certs/server.key")
	if err != nil {
		log.Fatalf("인증서 로드 실패: %v", err)
	}

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS13,
	}

	listener, err := tls.Listen("tcp", "0.0.0.0:8443", tlsConfig)
	if err != nil {
		log.Fatalf("TLS 리스너 시작 실패: %v", err)
	}
	defer listener.Close()

	log.Println("[ZeroGate Gateway] TLS 1.3 + gVisor Netstack 서버 대기 중 (:8443)...")

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("연결 수락 오류: %v", err)
			continue
		}
		go handleClient(conn)
	}
}

func handleClient(conn net.Conn) {
	defer conn.Close()
	log.Printf("[Gateway] 새 클라이언트 터널 연결됨: %s", conn.RemoteAddr())

	// 1. 클라이언트 세션별 유저스페이스 TCP/IP 스택 초기화 (목적지 백엔드: 127.0.0.1:9000)
	uStack, err := tunnel.NewUserStack("127.0.0.1:9000")
	if err != nil {
		log.Printf("[Gateway] UserStack 초기화 실패: %v", err)
		return
	}
	defer uStack.Stack.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var writeMu sync.Mutex

	// 2. [Outbound 고루틴] gVisor netstack -> TLS 터널 (SYN-ACK 및 HTTP 응답 패킷 반환)
	go func() {
		for {
			pkt := uStack.Endpoint.ReadContext(ctx)
			if pkt == nil {
				return // ctx 취소 시 종료
			}

			// gVisor PacketBuffer에서 전송할 Raw IPv4 바이트 추출
			view := pkt.ToView()
			rawReply := view.AsSlice()

			writeMu.Lock()
			err := protocol.WriteFrame(conn, rawReply)
			writeMu.Unlock()

			view.Release()
			pkt.DecRef()

			if err != nil {
				log.Printf("[Gateway] 응답 패킷 터널 전송 실패: %v", err)
				return
			}
		}
	}()

	// 3. [Inbound 루프] TLS 터널 -> gVisor netstack (클라이언트 패킷 주입)
	for {
		packet, err := protocol.ReadFrame(conn)
		if err != nil {
			if err != io.EOF {
				log.Printf("[Gateway] 프레임 읽기 오류: %v", err)
			}
			log.Printf("[Gateway] 클라이언트 연결 종료: %s", conn.RemoteAddr())
			return
		}

		// 받은 IP 패킷을 gVisor 네트워크 스택에 주입 -> tcp.Forwarder가 SYN을 받아 SYN-ACK 생성!
		uStack.InjectPacket(packet)
	}
}
