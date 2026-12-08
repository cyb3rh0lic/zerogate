package protocol

import (
	"encoding/binary"
	"fmt"
	"io"
)

const MaxPacketSize = 65535

// WriteFrame: [2바이트 길이 헤더][Raw IP 패킷] 형태로 스트림에 씁니다.
func WriteFrame(w io.Writer, packet []byte) error {
	if len(packet) > MaxPacketSize {
		return fmt.Errorf("패킷 크기 초과: %d bytes", len(packet))
	}

	// 2바이트 BigEndian 길이 헤더 생성
	header := make([]byte, 2)
	binary.BigEndian.PutUint16(header, uint16(len(packet)))

	if _, err := w.Write(header); err != nil {
		return err
	}
	_, err := w.Write(packet)
	return err
}

// ReadFrame: 스트림에서 정확히 1개의 IP 패킷 프레임만 읽어 반환
func ReadFrame(r io.Reader) ([]byte, error) {
	header := make([]byte, 2)
	// TCP 스트림에서 정확히 2바이트가 찰 때까지 대기하며 읽음
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}

	length := binary.BigEndian.Uint16(header)
	payload := make([]byte, length)

	// 헤더에 명시된 길이만큼 정확히 패킷 본문을 읽음
	if _, err := io.ReadFull(r, payload); err != nil {
		return nil, err
	}

	return payload, nil
}
