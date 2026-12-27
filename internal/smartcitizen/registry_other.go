//go:build !windows

package smartcitizen

func readSetting(string) (string, error) { return "", ErrNone }
