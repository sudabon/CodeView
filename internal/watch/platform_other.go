//go:build !(darwin && cgo) && !linux

package watch

func newPlatformWatcher(_ Options) (Watcher, bool) {
	return nil, false
}
