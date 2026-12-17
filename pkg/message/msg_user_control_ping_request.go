package message //nolint:dupl

import (
	"encoding/binary"
	"fmt"

	"github.com/bluenviron/gortmplib/pkg/rawmessage"
)

// UserControlPingRequest is a user control message.
type UserControlPingRequest struct {
	ServerTime uint32
}

func (m *UserControlPingRequest) unmarshal(raw *rawmessage.Message) error {
	if len(raw.Body) != 6 {
		return fmt.Errorf("invalid body size")
	}

	m.ServerTime = binary.BigEndian.Uint32(raw.Body[2:])

	return nil
}

func (m UserControlPingRequest) marshal() (*rawmessage.Message, error) {
	buf := make([]byte, 6)

	binary.BigEndian.PutUint16(buf, uint16(UserControlTypePingRequest))
	binary.BigEndian.PutUint32(buf[2:], m.ServerTime)

	return &rawmessage.Message{
		ChunkStreamID: ControlChunkStreamID,
		Type:          uint8(TypeUserControl),
		Body:          buf,
	}, nil
}
