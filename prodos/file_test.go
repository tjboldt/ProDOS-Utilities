// Copyright Terence J. Boldt (c)2021-2024
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

package prodos

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func TestWriteFileLastBlock(t *testing.T) {
	for _, size := range []int{512, 513, 1000, 1023, 1024, 1960, 131073, 131583, 131584} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			disk := NewMemoryFile(280 * 512)
			CreateVolume(disk, "TEST", 280)
			const path = "/TEST/DATA.BIN"
			data := bytes.Repeat([]byte{0xa5}, size)
			data[size-1] = 0x7e
			now := time.Now()
			if err := WriteFile(disk, path, 0x06, 0, now, now, data); err != nil {
				t.Fatal(err)
			}
			got, err := LoadFile(disk, path)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(data) {
				t.Fatalf("read %d bytes, want %d", len(got), len(data))
			}
			for i := range data {
				if got[i] != data[i] {
					t.Fatalf("byte %d: got %02x, want %02x", i, got[i], data[i])
				}
			}
			if used := size % 512; used != 0 {
				entry, err := GetFileEntry(disk, path)
				if err != nil {
					t.Fatal(err)
				}
				blocks, err := getDataBlocklist(disk, entry)
				if err != nil {
					t.Fatal(err)
				}
				last, err := ReadBlock(disk, blocks[len(blocks)-1])
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(last[used:], make([]byte, 512-used)) {
					t.Error("non-zero padding after end of file")
				}
			}
		})
	}
}

func TestCreateBlocklist(t *testing.T) {
	var tests = []struct {
		fileSize   uint32
		wantBlocks uint16
	}{
		{1, 1}, // seedling
		{512, 1},
		{513, 3}, // sapling
		{2048, 5},
		{2049, 6},
		{17128, 35},
		{131073, 260}, // tree
	}

	virtualDisk := NewMemoryFile(0x2000000)
	CreateVolume(virtualDisk, "VIRTUAL.DISK", 0xFFFE)

	for _, tt := range tests {
		testname := fmt.Sprintf("%d", tt.fileSize)
		t.Run(testname, func(t *testing.T) {
			blockList, err := createBlockList(virtualDisk, tt.fileSize)

			if err != nil {
				t.Error("got error, want nil")
			}
			if uint16(len(blockList)) != tt.wantBlocks {
				t.Errorf("got %d blocks, want %d", len(blockList), tt.wantBlocks)
			}
		})
	}
}
