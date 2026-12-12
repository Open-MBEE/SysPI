// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestPublishRejectsInvalidDigestBeforeLoadingRegistry(t *testing.T) {
	for _, args := range [][]string{
		{"--sha256=", "sensor.kpar"},
		{"--sha256", "", "sensor.kpar"},
		{"--sha256", "abc", "sensor.kpar"},
		{"--sha256", strings.Repeat("z", 64), "sensor.kpar"},
	} {
		var stderr bytes.Buffer
		if err := cmdPublish(t.Context(), args, io.Discard, &stderr); err != errUsage || !strings.Contains(stderr.String(), "SHA-256") {
			t.Fatalf("publish %q: got %v, stderr %q", args, err, stderr.String())
		}
	}
}
