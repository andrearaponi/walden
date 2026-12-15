package consolidate

// ObserveSnapshotWork exposes the observation seam only to this package's
// external tests, which can drive the real workflow/adoption/release callers.
// Those tests are serial and restore the observer before returning.
func ObserveSnapshotWork(observe func(operation, path string)) func() {
	previous := snapshotWork
	snapshotWork = observe
	return func() { snapshotWork = previous }
}
