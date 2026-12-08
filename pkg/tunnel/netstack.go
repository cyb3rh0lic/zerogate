package tunnel

import (
	"fmt"
	"io"
	"log"
	"net"

	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/header"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
	"gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
	"gvisor.dev/gvisor/pkg/waiter"
)

const nicID = 1

type UserStack struct {
	Stack    *stack.Stack
	Endpoint *channel.Endpoint
}

// NewUserStack: gVisor netstack을 초기화하고 모든 TCP 연결을 가로채 백엔드로 포워딩합니다.
func NewUserStack(backendAddr string) (*UserStack, error) {
	// 1. IPv4 및 TCP 프로토콜을 지원하는 네트워크 스택 생성
	s := stack.New(stack.Options{
		NetworkProtocols:   []stack.NetworkProtocolFactory{ipv4.NewProtocol},
		TransportProtocols: []stack.TransportProtocolFactory{tcp.NewProtocol},
	})

	// 2. 메모리 기반 가상 NIC(Channel Endpoint) 생성 (MTU 1500)
	ep := channel.New(512, 1500, "")
	if err := s.CreateNIC(nicID, ep); err != nil {
		return nil, fmt.Errorf("CreateNIC 실패: %v", err)
	}

	// 3. Promiscuous 모드 및 Spoofing 활성화 (임의의 목적지 IP 10.100.0.x 패킷을 모두 수락하기 위함)
	s.SetPromiscuousMode(nicID, true)
	s.SetSpoofing(nicID, true)

	// 4. 기본 라우팅 테이블 등록 (응답 패킷을 nicID로 내보냄)
	s.SetRouteTable([]tcpip.Route{
		{
			Destination: header.IPv4EmptySubnet,
			NIC:         nicID,
		},
	})

	// 5. TCP Forwarder 등록: 클라이언트가 10.100.0.x의 어떤 포트로 TCP 접속을 시도하든 가로챔
	fwd := tcp.NewForwarder(s, 0, 256, func(r *tcp.ForwarderRequest) {
		id := r.ID()
		log.Printf("[Netstack TCP] 연결 요청 수신: %s -> %s",
			id.Remote, id.Local)

		var wq waiter.Queue
		epConn, err := r.CreateEndpoint(&wq)
		if err != nil {
			log.Printf("[Netstack TCP] 엔드포인트 생성 실패: %v", err)
			r.Complete(true) // RST 패킷 전송
			return
		}
		r.Complete(false)

		// gVisor 엔드포인트를 Go 표준 net.Conn으로 래핑
		clientConn := gonet.NewTCPConn(&wq, epConn)

		// 백엔드 실제 서비스로 L4 프록싱 수행
		go proxyTCP(clientConn, backendAddr)
	})

	s.SetTransportProtocolHandler(tcp.ProtocolNumber, fwd.HandlePacket)

	return &UserStack{Stack: s, Endpoint: ep}, nil
}

// InjectPacket: 클라이언트에서 온 Raw IPv4 패킷을 gVisor 스택으로 밀어 넣습니다.
func (u *UserStack) InjectPacket(raw []byte) {
	pkt := stack.NewPacketBuffer(stack.PacketBufferOptions{
		Payload: buffer.MakeWithData(raw),
	})
	defer pkt.DecRef()
	u.Endpoint.InjectInbound(ipv4.ProtocolNumber, pkt)
}

// proxyTCP: 유저스페이스 TCP 연결과 실제 백엔드 서버 간의 양방향 데이터 복사
func proxyTCP(src net.Conn, backendAddr string) {
	defer src.Close()

	dst, err := net.Dial("tcp", backendAddr)
	if err != nil {
		log.Printf("[Proxy] 백엔드 연결 실패 (%s): %v", backendAddr, err)
		return
	}
	defer dst.Close()

	go io.Copy(dst, src)
	io.Copy(src, dst)
}
