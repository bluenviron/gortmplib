package chunk

import (
	"encoding/binary"
	"io"
)

// Chunk2 is a type 2 chunk.
// Neither the stream ID nor the
// message length is included; this chunk has the same stream ID and
// message length as the preceding chunk.
type Chunk2 struct {
	ChunkStreamID  byte
	TimestampDelta uint32
	Body           []byte
}

// GetBody returns the chunk body.
func (c Chunk2) GetBody() []byte {
	return c.Body
}

// Read reads the chunk.
func (c *Chunk2) Read(r io.Reader, bodyLen uint32, _ bool) error {
	header := make([]byte, 4)
	_, err := io.ReadFull(r, header)
	if err != nil {
		return err
	}

	c.ChunkStreamID = header[0] & 0x3F
	c.TimestampDelta = bigEndianUint24(header[1:])

	if c.TimestampDelta >= 0xFFFFFF {
		_, err = io.ReadFull(r, header[:4])
		if err != nil {
			return err
		}

		c.TimestampDelta = binary.BigEndian.Uint32(header)
	}

	c.Body = make([]byte, bodyLen)
	_, err = io.ReadFull(r, c.Body)
	return err
}

func (c Chunk2) marshalSize() int {
	n := 4 + len(c.Body)
	if c.TimestampDelta >= 0xFFFFFF {
		n += 4
	}
	return n
}

// MarshalHeaderTo writes the chunk header, that is the chunk without its body, into buf.
// buf must be large enough to contain the header (8 bytes are always enough).
// It returns the number of bytes written.
func (c Chunk2) MarshalHeaderTo(buf []byte, _ bool) int {
	buf[0] = 2<<6 | c.ChunkStreamID

	if c.TimestampDelta >= 0xFFFFFF {
		bigEndianPutUint24(buf[1:], 0xFFFFFF)
		binary.BigEndian.PutUint32(buf[4:], c.TimestampDelta)
		return 8
	}

	bigEndianPutUint24(buf[1:], c.TimestampDelta)
	return 4
}

// Marshal writes the chunk.
//
// Deprecated: not used anymore.
func (c Chunk2) Marshal(_ bool) ([]byte, error) {
	buf := make([]byte, c.marshalSize())
	n := c.MarshalHeaderTo(buf, false)
	copy(buf[n:], c.Body)
	return buf, nil
}
