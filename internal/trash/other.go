//go:build !darwin && !linux

package trash

import "errors"

func newPlatformTrasher() Trasher {
	return Func(func(string) error {
		return errors.New("この OS ではゴミ箱への移動に対応していません")
	})
}
