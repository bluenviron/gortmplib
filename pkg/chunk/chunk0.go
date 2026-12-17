package chunk

import (
	"encoding/binary"
	"io"
)

func bigEndianUint24(buf []byte) uint32 {
	_ = buf[2] // bounds check hint
	return uint32(buf[0])<<16 | uint32(buf[1])<<8 | uint32(buf[2])
}

func bigEndianPutUint24(buf []byte, v uint32) {
	_ = buf[2] // bounds check hint
	buf[0] = byte(v >> 16)
	buf[1] = byte(v >> 8)
	buf[2] = byte(v)
}

// Chunk0 is a type 0 chunk.
// This type MUST be used at
// the start of a chunk stream, and whenever the stream timestamp goes
// backward (e.g., because of a backward seek).
type Chunk0 struct {
	ChunkStreamID   byte
	Timestamp       uint32
	BodyLen         uint32
	Type            uint8
	MessageStreamID uint32
	Body            []byte
}

// GetBody returns the chunk body.
func (c Chunk0) GetBody() []byte {
	return c.Body
}

// Read reads the chunk.
func (c *Chunk0) Read(r io.Reader, maxBodyLen uint32, _ bool) error {
	header := make([]byte, 12)
	_, err := io.ReadFull(r, header)
	if err != nil {
		return err
	}

	c.ChunkStreamID = header[0] & 0x3F
	c.Timestamp = bigEndianUint24(header[1:])
	c.BodyLen = bigEndianUint24(header[4:])
	c.Type = header[7]
	c.MessageStreamID = binary.BigEndian.Uint32(header[8:])

	if c.Timestamp >= 0xFFFFFF {
		_, err = io.ReadFull(r, header[:4])
		if err != nil {
			return err
		}

		c.Timestamp = binary.BigEndian.Uint32(header)
	}

	chunkBodyLen := min(c.BodyLen, maxBodyLen)

	c.Body = make([]byte, chunkBodyLen)
	_, err = io.ReadFull(r, c.Body)
	return err
}

func (c Chunk0) marshalSize() int {
	n := 12 + len(c.Body)
	if c.Timestamp >= 0xFFFFFF {
		n += 4
	}
	return n
}

// MarshalHeaderTo writes the chunk header, that is the chunk without its body, into buf.
// buf must be large enough to contain the header (16 bytes are always enough).
// It returns the number of bytes written.
func (c Chunk0) MarshalHeaderTo(buf []byte, _ bool) int {
	buf[0] = c.ChunkStreamID
	bigEndianPutUint24(buf[4:], c.BodyLen)
	buf[7] = c.Type
	binary.BigEndian.PutUint32(buf[8:], c.MessageStreamID)

	if c.Timestamp >= 0xFFFFFF {
		bigEndianPutUint24(buf[1:], 0xFFFFFF)
		binary.BigEndian.PutUint32(buf[12:], c.Timestamp)
		return 16
	}

	bigEndianPutUint24(buf[1:], c.Timestamp)
	return 12
}

// Marshal writes the chunk.
//
// Deprecated: not used anymore.
func (c Chunk0) Marshal(_ bool) ([]byte, error) {
	buf := make([]byte, c.marshalSize())
	n := c.MarshalHeaderTo(buf, false)
	copy(buf[n:], c.Body)
	return buf, nil
}
