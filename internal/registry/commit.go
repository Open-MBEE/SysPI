// SPDX-License-Identifier: Apache-2.0

//go:build !windows

package registry

import (
	"errors"
	"os"
	"path/filepath"
)

func commitRelease(staged, final string) error {
	dir, err := os.Open(filepath.Dir(final))
	if err != nil {
		return err
	}
	defer dir.Close()
	return linkAndSync(staged, final, dir.Sync)
}

func linkAndSync(staged, final string, syncDir func() error) error {
	if err := os.Link(staged, final); err != nil {
		return err
	}
	if err := syncDir(); err != nil {
		return errors.Join(err, os.Remove(final))
	}
	return nil
}
