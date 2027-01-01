// Copyright Terence J. Boldt (c)2027
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

// This file provides tests for adding files from the host

package prodos

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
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

func TestConvertTextLineEndings(t *testing.T) {
	var tests = []struct {
		name string
		text string
		want string
	}{
		{"Windows", "a\r\nb\r\n", "a\rb\r"},
		{"Unix", "a\nb\n", "a\rb\r"},
		{"AppleII", "a\rb\r", "a\rb\r"},
		{"Mixed", "a\r\nb\nc\rd", "a\rb\rc\rd"},
		{"BlankLines", "a\r\n\r\nb\n\nc", "a\r\rb\r\rc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, fileType, got, err := convertFileByType("test.txt", []byte(tt.text), false)
			if err != nil {
				t.Fatal(err)
			}
			if fileType != 0x04 {
				t.Errorf("got file type %02x, want 04", fileType)
			}
			if string(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestWriteFileFromImage(t *testing.T) {
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, image.NewGray(image.Rect(0, 0, 28, 19))); err != nil {
		t.Fatal(err)
	}
	valid := buffer.Bytes()

	var tests = []struct {
		name    string
		file    string
		content []byte
		wantErr bool
	}{
		{"Valid", "test.png", valid, false},
		{"Empty", "test.png", nil, true},
		{"NotAnImage", "test.png", []byte("not an image"), true},
		{"Truncated", "test.png", valid[:len(valid)/2], true},
		{"InvalidJpeg", "test.jpg", []byte("not an image"), true},
	}

	for _, colour := range []bool{false, true} {
		for _, tt := range tests {
			t.Run(fmt.Sprintf("%s/colour=%t", tt.name, colour), func(t *testing.T) {
				disk := NewMemoryFile(280 * 512)
				CreateVolume(disk, "TEST", 280)
				before := bytes.Clone(disk.data)
				hostFile := filepath.Join(t.TempDir(), tt.file)
				if err := os.WriteFile(hostFile, tt.content, 0o644); err != nil {
					t.Fatal(err)
				}

				err := WriteFileFromFile(disk, "/TEST/IMAGE", 0, 0, time.Now(), hostFile, nil, false, colour)
				if !tt.wantErr {
					if err != nil {
						t.Fatal(err)
					}
					got, err := LoadFile(disk, "/TEST/IMAGE")
					if err != nil {
						t.Fatal(err)
					}
					if len(got) != 8192 {
						t.Errorf("read %d bytes, want 8192", len(got))
					}
					return
				}
				if err == nil {
					t.Fatal("got nil, want error")
				}
				if !strings.Contains(err.Error(), tt.file) {
					t.Errorf("error %q does not name the file", err)
				}
				if !bytes.Equal(before, disk.data) {
					t.Error("failed import modified the volume")
				}
			})
		}
	}
}
