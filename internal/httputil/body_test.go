package httputil

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadAllLimit(t *testing.T) {
	b, err := ReadAllLimit(strings.NewReader("abc"), 10)
	require.NoError(t, err)
	require.Equal(t, []byte("abc"), b)
}

func TestReadAllLimit_TooLarge(t *testing.T) {
	_, err := ReadAllLimit(strings.NewReader(strings.Repeat("a", 11)), 10)
	require.Error(t, err)
}

func TestReadAllLimit_BadLimit(t *testing.T) {
	_, err := ReadAllLimit(strings.NewReader("a"), 0)
	require.Error(t, err)
}

type errReader struct{}

func (errReader) Read(_ []byte) (int, error) { return 0, errors.New("boom") }

func TestReadAllLimit_ReadError(t *testing.T) {
	_, err := ReadAllLimit(io.Reader(errReader{}), 10)
	require.Error(t, err)
}

