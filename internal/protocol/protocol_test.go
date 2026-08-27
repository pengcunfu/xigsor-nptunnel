package protocol

import (
	"bytes"
	"reflect"
	"testing"
)

func TestControlFrameRoundTrip(t *testing.T) {
	orig := &Message{Type: TypeOpenTunnel, Name: "pc1", Tunnel: "ssh"}
	var buf bytes.Buffer
	if err := WriteControl(&buf, orig); err != nil {
		t.Fatalf("WriteControl: %v", err)
	}
	got, err := ReadControl(&buf)
	if err != nil {
		t.Fatalf("ReadControl: %v", err)
	}
	if !reflect.DeepEqual(got, orig) {
		t.Fatalf("round-trip mismatch: got %+v want %+v", got, orig)
	}
}

func TestUDPFrameRoundTrip(t *testing.T) {
	payload := EncodeUDP(42, []byte("hello udp"))
	sid, data, err := DecodeUDP(payload)
	if err != nil {
		t.Fatalf("DecodeUDP: %v", err)
	}
	if sid != 42 || string(data) != "hello udp" {
		t.Fatalf("mismatch: sid=%d data=%q", sid, data)
	}
}

func TestReadFramePartialData(t *testing.T) {
	// 验证帧读取在写入分块时也能正确还原（TCP 粘包/拆包模拟）。
	payload := []byte("0123456789")
	var buf bytes.Buffer
	if err := WriteFrame(&buf, KindUDP, payload); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	data := buf.Bytes()

	// 分段读取
	var piece bytes.Buffer
	piece.Write(data[:2])
	piece.Write(data[2:6])
	piece.Write(data[6:])
	kind, got, err := ReadFrame(&piece)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	if kind != KindUDP || !bytes.Equal(got, payload) {
		t.Fatalf("mismatch: kind=%d got=%q want=%q", kind, got, payload)
	}
}

func TestFrameTooLarge(t *testing.T) {
	var buf bytes.Buffer
	// 手工构造一个声称长度超限的帧头
	hdr := []byte{0x05, 0x00, 0x00, 0x00, KindControl} // 5GB
	buf.Write(hdr)
	_, _, err := ReadFrame(&buf)
	if err == nil {
		t.Fatal("expected error for oversized frame")
	}
}
