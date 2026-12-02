// Package compression сжимает данные в формате gzip
package compression

import (
	"bytes"
	"compress/gzip"
	"io"
	"sync"
)

var writerPool = sync.Pool{
	New: func() interface{} {
		return gzip.NewWriter(io.Discard)
	},
}

type writer struct {
	gzip *gzip.Writer
}

// NewWriter создаёт поток сжатия gzip после записи нужно вызвать Close
func NewWriter(destination io.Writer) io.WriteCloser {
	w := writerPool.Get().(*gzip.Writer)
	w.Reset(destination)
	return &writer{gzip: w}
}

func (w *writer) Write(data []byte) (int, error) {
	if w.gzip == nil {
		return 0, io.ErrClosedPipe
	}
	return w.gzip.Write(data)
}

func (w *writer) Close() error {
	if w.gzip == nil {
		return nil
	}
	err := w.gzip.Close()
	w.gzip.Reset(io.Discard)
	writerPool.Put(w.gzip)
	w.gzip = nil
	return err
}

// Compress сжимает данные в формате gzip
func Compress(data []byte) ([]byte, error) {
	var buffer bytes.Buffer
	w := NewWriter(&buffer)
	if _, err := w.Write(data); err != nil {
		_ = w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
