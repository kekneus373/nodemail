package protocol

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

type shortWriter struct {
	bytes.Buffer
}

func (w *shortWriter) Write(p []byte) (int, error) {
	n := 2
	if len(p) < n {
		n = len(p)
	}
	return w.Buffer.Write(p[:n])
}

func TestWriteHandlesShortWriter(t *testing.T) {
	var output shortWriter
	if err := Write(&output, Message{Type: "DATA", TransferID: "tr-0123456789abcdef0123456789abcdef", Data: []byte("payload")}); err != nil {
		t.Fatal(err)
	}
	data := output.Bytes()
	if len(data) < 4 {
		t.Fatal("frame header missing")
	}
	message, err := Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if message.Type != "DATA" || string(message.Data) != "payload" {
		t.Fatalf("unexpected message: %+v", message)
	}
}

func TestWriteRejectsWriterErrors(t *testing.T) {
	errWriter := errorWriter{}
	if err := Write(errWriter, Message{Type: "HELLO", NodeID: "nm1-test"}); err == nil {
		t.Fatal("Write succeeded with failing writer")
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) {
	return 0, io.ErrClosedPipe
}

func TestMessageJSONRoundTrip(t *testing.T) {
	payload, err := json.Marshal(Message{Type: "ACK", TransferID: "tr-0123456789abcdef0123456789abcdef", Status: "received", Offset: 1024})
	if err != nil {
		t.Fatal(err)
	}
	var message Message
	if err := json.Unmarshal(payload, &message); err != nil {
		t.Fatal(err)
	}
	if message.Status != "received" || message.Offset != 1024 {
		t.Fatalf("unexpected message: %+v", message)
	}
}
