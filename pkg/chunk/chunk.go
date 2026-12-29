// Package chunk implements RTMP chunks.
package chunk

import (
	"io"
)

// Chunk is a chunk.
type Chunk interface {
	// Read reads the chunk.
	Read(r io.Reader, bodyLen uint32, hasExtendedTimestamp bool) error

	// Write writes the chunk.
	// scratch is a shared 16-byte scratch buffer to improve performance.
	// hasExtendedTimestamp specifies whether the preceding chunk used an extended timestamp.
	Write(w io.Writer, scratch []byte, hasExtendedTimestamp bool) error

	// GetBody returns the chunk body.
	//
	// Deprecated: use the concrete chunk's Body field instead.
	GetBody() []byte

	// MarshalHeaderTo writes the chunk header into buf and returns the number of bytes written.
	// buf must be large enough to contain the header (16 bytes are always enough).
	//
	// Deprecated: use the concrete chunk's Write method instead.
	MarshalHeaderTo(buf []byte, hasExtendedTimestamp bool) int

	// Marshal writes the chunk.
	//
	// Deprecated: not used anymore.
	Marshal(hasExtendedTimestamp bool) ([]byte, error)
}
