//go:build linux

package trash

func newPlatformTrasher() Trasher {
	return &XDGTrasher{}
}
