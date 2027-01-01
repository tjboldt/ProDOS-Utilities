// Copyright Terence J. Boldt (c)2021-2024
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

package prodos

import (
	"bytes"
	"errors"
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

func TestWriteTreeFileIndexBoundaries(t *testing.T) {
	for _, size := range []int{
		260608, 260609, 261120, 261121, 261632, 262143, 262144, 262145, // around 2 index blocks
		391169, 392193, 392704, 393216, 393217, // around 3 index blocks
		0xFFFFFF, // largest ProDOS file
	} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			disk := NewMemoryFile(0xFFFE * 512)
			CreateVolume(disk, "TEST", 0xFFFE)
			const path = "/TEST/DATA.BIN"
			data := make([]byte, size)
			for i := range data {
				// vary by block so that misplaced blocks are detected
				data[i] = byte(i/512*7+i%251) | 1
			}
			now := time.Now()
			if err := WriteFile(disk, path, 0x06, 0, now, now, data); err != nil {
				t.Fatal(err)
			}
			got, err := LoadFile(disk, path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, data) {
				t.Error("data read back does not match data written")
			}
		})
	}
}

func TestWriteFileTooLarge(t *testing.T) {
	disk := NewMemoryFile(0xFFFE * 512)
	CreateVolume(disk, "TEST", 0xFFFE)
	now := time.Now()
	// end of file is 24 bits so exactly 16 MB does not fit
	if err := WriteFile(disk, "/TEST/DATA.BIN", 0x06, 0, now, now, make([]byte, 0x1000000)); err == nil {
		t.Error("got nil, want error")
	}
}

func freeBlocks(t *testing.T, disk *MemoryFile, totalBlocks uint16) uint16 {
	t.Helper()
	bitmap, err := ReadVolumeBitmap(disk)
	if err != nil {
		t.Fatal(err)
	}
	return GetFreeBlockCount(bitmap, totalBlocks)
}

func TestWriteFileDiskFull(t *testing.T) {
	const totalBlocks = 280
	disk := NewMemoryFile(totalBlocks * 512)
	CreateVolume(disk, "TEST", totalBlocks)
	now := time.Now()
	free := freeBlocks(t, disk, totalBlocks)

	// leave few enough blocks that one sapling file can fill the rest
	filler := make([]byte, 100*512)
	if err := WriteFile(disk, "/TEST/FILLER", 0x06, 0, now, now, filler); err != nil {
		t.Fatal(err)
	}
	free -= 101
	if got := freeBlocks(t, disk, totalBlocks); got != free {
		t.Fatalf("got %d free blocks, want %d", got, free)
	}

	// one block too many, including the index block
	tooBig := make([]byte, int(free)*512)
	before := bytes.Clone(disk.data)
	if err := WriteFile(disk, "/TEST/BIG", 0x06, 0, now, now, tooBig); !errors.Is(err, ErrDiskFull) {
		t.Fatalf("got %v, want %v", err, ErrDiskFull)
	}
	if !bytes.Equal(before, disk.data) {
		t.Error("failed write modified the volume")
	}

	// exact fit
	if err := WriteFile(disk, "/TEST/FITS", 0x06, 0, now, now, tooBig[512:]); err != nil {
		t.Fatal(err)
	}
	if got := freeBlocks(t, disk, totalBlocks); got != 0 {
		t.Errorf("got %d free blocks, want 0", got)
	}

	// completely full
	if err := WriteFile(disk, "/TEST/SMALL", 0x06, 0, now, now, []byte{1}); !errors.Is(err, ErrDiskFull) {
		t.Errorf("got %v, want %v", err, ErrDiskFull)
	}
	if err := CreateDirectory(disk, "/TEST/DIR"); !errors.Is(err, ErrDiskFull) {
		t.Errorf("got %v, want %v", err, ErrDiskFull)
	}
}

func TestWriteFileDirectoryFullKeepsFreeSpace(t *testing.T) {
	const totalBlocks = 280
	disk := NewMemoryFile(totalBlocks * 512)
	CreateVolume(disk, "TEST", totalBlocks)
	now := time.Now()
	// the volume directory holds 51 entries and cannot be expanded
	for i := 0; i < 51; i++ {
		if err := WriteFile(disk, fmt.Sprintf("/TEST/F%d", i), 0x06, 0, now, now, []byte{1}); err != nil {
			t.Fatal(err)
		}
	}
	free := freeBlocks(t, disk, totalBlocks)

	if err := WriteFile(disk, "/TEST/LAST", 0x06, 0, now, now, make([]byte, 2048)); err == nil {
		t.Error("got nil, want error")
	}
	if got := freeBlocks(t, disk, totalBlocks); got != free {
		t.Errorf("got %d free blocks, want %d", got, free)
	}
}

func TestExpandDirectoryDiskFull(t *testing.T) {
	const totalBlocks = 280
	disk := NewMemoryFile(totalBlocks * 512)
	CreateVolume(disk, "TEST", totalBlocks)
	now := time.Now()
	if err := CreateDirectory(disk, "/TEST/DIR"); err != nil {
		t.Fatal(err)
	}
	// fill the only block of the directory
	for i := 0; i < 12; i++ {
		if err := WriteFile(disk, fmt.Sprintf("/TEST/DIR/F%d", i), 0x06, 0, now, now, []byte{1}); err != nil {
			t.Fatal(err)
		}
	}
	// use up the remaining space with two sapling files
	if err := WriteFile(disk, "/TEST/FILLER1", 0x06, 0, now, now, make([]byte, 100*512)); err != nil {
		t.Fatal(err)
	}
	free := freeBlocks(t, disk, totalBlocks)
	if err := WriteFile(disk, "/TEST/FILLER2", 0x06, 0, now, now, make([]byte, int(free-1)*512)); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(disk, "/TEST/DIR/LAST", 0x06, 0, now, now, []byte{1}); !errors.Is(err, ErrDiskFull) {
		t.Errorf("got %v, want %v", err, ErrDiskFull)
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
		{260608, 512}, // 509 data + 2 index + 1 master index
		{260609, 513},
		{261120, 513},
		{261121, 514},
		{262144, 515}, // two full index blocks
		{262145, 517}, // third index block
		{0xFFFFFF, 32897},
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
