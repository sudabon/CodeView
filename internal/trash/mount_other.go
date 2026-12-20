//go:build !unix

package trash

import "errors"

func findMountRoot(string) (string, error) {
	return "", errors.New("mount root discovery unsupported on this platform")
}
