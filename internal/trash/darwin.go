//go:build darwin

package trash

func newPlatformTrasher() Trasher {
	return &DarwinTrasher{}
}
