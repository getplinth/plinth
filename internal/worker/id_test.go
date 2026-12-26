package worker

import "testing"

// Two replicas both have a worker 0; their names must still differ.
func TestNewIDDoesNotRepeat(t *testing.T) {
	seen := map[string]bool{}
	for range 10000 {
		id := newID(0)
		if seen[id] {
			t.Fatalf("repeated worker id %q", id)
		}
		seen[id] = true
	}
}
