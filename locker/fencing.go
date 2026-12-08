package locker

// FencedLease optionally exposes a monotonically increasing ownership epoch.
// Downstream resources must enforce the epoch to reject stale writers.
type FencedLease interface {
	Lease
	FencingToken() uint64
}
