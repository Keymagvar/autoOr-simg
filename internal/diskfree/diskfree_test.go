package diskfree

import "testing"

func TestBytes(t *testing.T) {
	n, err := Bytes(t.TempDir())
	if err != nil || n == 0 {
		t.Fatalf("Bytes = %d, %v", n, err)
	}
}
