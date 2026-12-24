package protocol

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

const (
	Version      = 1
	MaxFrameSize = 16 << 20
)

type Message struct {
	Version    int    `json:"version"`
	Type       string `json:"type"`
	NodeID     string `json:"node_id,omitempty"`
	TransferID string `json:"transfer_id,omitempty"`
	FileName   string `json:"file_name,omitempty"`
	PeerNodeID string `json:"peer_node_id,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Checksum   string `json:"checksum,omitempty"`
	Offset     int64  `json:"offset,omitempty"`
	Data       []byte `json:"data,omitempty"`
	Status     string `json:"status,omitempty"`
	Message    string `json:"message,omitempty"`
	Signature  []byte `json:"signature,omitempty"`
	PublicKey  string `json:"public_key,omitempty"`
}

func Write(w io.Writer, message Message) error {
	message.Version = Version
	payload, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(payload) > MaxFrameSize {
		return fmt.Errorf("frame exceeds %d bytes", MaxFrameSize)
	}
	header := make([]byte, 4)
	binary.BigEndian.PutUint32(header, uint32(len(payload)))
	if err := writeFull(w, header); err != nil {
		return err
	}
	if err := writeFull(w, payload); err != nil {
		return err
	}
	return nil
}

func writeFull(w io.Writer, payload []byte) error {
	for len(payload) > 0 {
		n, err := w.Write(payload)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		payload = payload[n:]
	}
	return nil
}

func Read(r io.Reader) (Message, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return Message{}, err
	}
	size := binary.BigEndian.Uint32(header)
	if size == 0 || size > MaxFrameSize {
		return Message{}, fmt.Errorf("invalid frame size %d", size)
	}
	payload := make([]byte, size)
	if _, err := io.ReadFull(r, payload); err != nil {
		return Message{}, err
	}
	var message Message
	if err := json.Unmarshal(payload, &message); err != nil {
		return Message{}, err
	}
	if message.Version != Version {
		return Message{}, fmt.Errorf("unsupported protocol version %d", message.Version)
	}
	return message, nil
}
