// Copyright Terence J. Boldt (c)2024-2027
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

// This file provides tests for directories on
// a ProDOS drive image

package prodos

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCreateDirectoryWithoutPathFails(t *testing.T) {
	t.Run("TestCreateDirectoryWithoutPathFails", func(t *testing.T) {
		file := NewMemoryFile(0x2000000)

		CreateVolume(file, "test.volume", 1024)

		err := CreateDirectory(file, "")

		if err == nil {
			t.Errorf("got nil, want non-nil")
		}
	})
}

func TestCreateDuplicateDirectoryFails(t *testing.T) {
	t.Run("TestCreateDuplicateDirectoryFails", func(t *testing.T) {
		file := NewMemoryFile(0x2000000)

		CreateVolume(file, "test.volume", 1024)

		err := CreateDirectory(file, "duplicate")
		if err != nil {
			t.Errorf("failed to create directory: %s", err)
		}

		err = CreateDirectory(file, "duplicate")

		if err == nil {
			t.Error("got nil, want non-nil")
		}
	})
}

func TestCreateAndReadDirectory(t *testing.T) {
	var tests = []struct {
		testName      string
		createPath    string
		readPath      string
		expectedCount int
	}{
		{"checkRoot", "", "/test", 0},
		{"checkCreateInRoot", "one", "/test", 1},
		{"checkRootCreateInSub", "/test/one/two", "/test", 1},
		{"checkSub", "", "/test/one", 1},
	}

	file := NewMemoryFile(0x2000000)
	CreateVolume(file, "test", 1024)

	for _, tt := range tests {
		t.Run(tt.testName, func(t *testing.T) {
			if len(tt.createPath) > 0 {
				CreateDirectory(file, tt.createPath)
			}
			_, _, fileEntries, err := ReadDirectory(file, tt.readPath)

			if err != nil {
				t.Errorf("got error %s", err)
			}
			got := len(fileEntries)
			if got != int(tt.expectedCount) {
				t.Errorf("got %d, want %d", got, tt.expectedCount)
			}
		})
	}
}

// newDiskWithFiles creates a volume with files F0, F1, ... in the volume directory
func newDiskWithFiles(t *testing.T, count int) *MemoryFile {
	t.Helper()
	disk := NewMemoryFile(280 * 512)
	CreateVolume(disk, "TEST", 280)
	now := time.Now()
	for i := 0; i < count; i++ {
		if err := WriteFile(disk, fmt.Sprintf("/TEST/F%d", i), 0x06, 0, now, now, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	return disk
}

func TestReadMissingDirectory(t *testing.T) {
	// the first directory block holds 12 files and the volume directory 51
	for _, count := range []int{0, 1, 12, 13, 51} {
		for _, path := range []string{"/TEST/NOPE", "/TEST/NOPE/SUB"} {
			t.Run(fmt.Sprintf("%d files%s", count, path), func(t *testing.T) {
				disk := newDiskWithFiles(t, count)
				_, _, _, err := ReadDirectory(disk, path)
				if err == nil {
					t.Fatal("got nil, want error")
				}
				if !strings.Contains(err.Error(), "directory not found: /TEST/NOPE") {
					t.Errorf("got %q, want directory not found", err)
				}
			})
		}
	}
}

func TestReadDirectoryWithBlankBootBlock(t *testing.T) {
	for _, count := range []int{0, 12, 13, 51} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			disk := newDiskWithFiles(t, count)
			if err := WriteBlock(disk, 0, make([]byte, 512)); err != nil {
				t.Fatal(err)
			}
			_, _, files, err := ReadDirectory(disk, "/TEST")
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != count {
				t.Errorf("got %d files, want %d", len(files), count)
			}
		})
	}
}

func TestFindDirectoryAfterFirstBlock(t *testing.T) {
	disk := newDiskWithFiles(t, 20)
	if err := CreateDirectory(disk, "/TEST/DIR"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := WriteFile(disk, "/TEST/DIR/FILE", 0x06, 0, now, now, []byte{1}); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(disk, "/TEST/DIR/FILE"); err != nil {
		t.Error(err)
	}
}

func TestDeleteFileAfterFirstDirectoryBlock(t *testing.T) {
	const count = 30
	// first and last entries in the first three directory blocks
	for _, target := range []int{0, 11, 12, 13, 24, 25, 29} {
		t.Run(fmt.Sprint(target), func(t *testing.T) {
			disk := newDiskWithFiles(t, count)
			if err := DeleteFile(disk, fmt.Sprintf("/TEST/F%d", target)); err != nil {
				t.Fatal(err)
			}
			volumeHeader, _, files, err := ReadDirectory(disk, "/TEST")
			if err != nil {
				t.Fatal(err)
			}
			if volumeHeader.VolumeName != "TEST" {
				t.Errorf("volume name is %q, want TEST", volumeHeader.VolumeName)
			}
			if len(files) != count-1 {
				t.Errorf("got %d files, want %d", len(files), count-1)
			}
			for i := 0; i < count; i++ {
				got, err := LoadFile(disk, fmt.Sprintf("/TEST/F%d", i))
				if i == target {
					if err == nil {
						t.Errorf("F%d still exists", i)
					}
				} else if err != nil {
					t.Errorf("F%d: %s", i, err)
				} else if !bytes.Equal(got, []byte{byte(i)}) {
					t.Errorf("F%d: got %x", i, got)
				}
			}
		})
	}
}
