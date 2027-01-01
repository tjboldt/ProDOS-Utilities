// Copyright Terence J. Boldt (c)2021-2024
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

// This file provides tests for adding files from the host

package prodos

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWriteFileFromSmallFile(t *testing.T) {
	// the AppleSingle magic number, which is also a truncated header
	content := []byte{0x00, 0x05, 0x16, 0x00}

	for size := 0; size <= len(content); size++ {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			disk := NewMemoryFile(280 * 512)
			CreateVolume(disk, "TEST", 280)
			hostFile := filepath.Join(t.TempDir(), "small")
			if err := os.WriteFile(hostFile, content[:size], 0o644); err != nil {
				t.Fatal(err)
			}

			if err := WriteFileFromFile(disk, "/TEST/SMALL", 0, 0, time.Now(), hostFile, nil, false, false); err != nil {
				t.Fatal(err)
			}
			got, err := LoadFile(disk, "/TEST/SMALL")
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, content[:size]) {
				t.Errorf("got %x, want %x", got, content[:size])
			}
		})
	}
}
