package rc4rw_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bluenviron/gortmplib/pkg/rc4rw"
)

var _ io.ReadWriter = (*rc4rw.ReadWriter)(nil)

func TestReadWriterWritePreservesInput(t *testing.T) {
	var wire bytes.Buffer
	key := []byte("test key")
	rw, err := rc4rw.New(&wire, key, key)
	require.NoError(t, err)

	var expected []byte
	for _, s := range []string{"first message", "small", "a longer second batch of bytes"} {
		p := []byte(s)
		var n int
		n, err = rw.Write(p)
		require.NoError(t, err)
		require.Equal(t, len(p), n)
		require.Equal(t, s, string(p))
		expected = append(expected, s...)
	}

	require.NotEqual(t, expected, wire.Bytes())
	decoded := make([]byte, len(expected))
	_, err = io.ReadFull(rw, decoded)
	require.NoError(t, err)
	require.Equal(t, expected, decoded)
}
