package pool

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

type testObject struct {
	value int
}

func (o *testObject) Reset() {
	o.value = 0
}

func TestPoolCreateAndReset(t *testing.T) {
	p := New(func() *testObject { return &testObject{value: 42} })
	object := p.Get()
	require.Equal(t, 42, object.value)

	p.Put(object)
	require.Zero(t, object.value)
}

func TestPoolParallel(t *testing.T) {
	p := New(func() *testObject { return &testObject{} })
	for i := range 8 {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			t.Parallel()
			for range 100 {
				object := p.Get()
				require.Zero(t, object.value)
				object.value = 42
				p.Put(object)
			}
		})
	}
}
