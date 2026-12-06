package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"embed"
	"fmt"
)

// Release builds include both native filter architectures and their license notices.
//
//go:embed camera_payload/*
var cameraPayload embed.FS

func cameraBinary(bits int) ([]byte, error) {
	name := fmt.Sprintf("camera_payload/VirtualBlendCamera%d.dll", bits)
	data, err := cameraPayload.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("Built-in camera filter is missing. Use a full GitHub release, not a source-only build")
	}
	expected := map[int]string{32: "aa3ebdf03dea7f3aab3dd7b724751f49ed71672256b57c6a19aa6809cabf30ba", 64: "72812f5363d8ecb45632253f8c8c888844b1b62e27616f3c8cc21064ccde25e5"}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != expected[bits] {
		return nil, fmt.Errorf("Embedded camera checksum mismatch")
	}
	f, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("Invalid camera filter: %w", err)
	}
	defer f.Close()
	machine := uint16(pe.IMAGE_FILE_MACHINE_AMD64)
	if bits == 32 {
		machine = pe.IMAGE_FILE_MACHINE_I386
	}
	if f.Machine != machine || f.Characteristics&0x2000 == 0 {
		return nil, fmt.Errorf("Unexpected camera filter architecture or file type")
	}
	return data, nil
}
func cameraPayloadReady() bool {
	_, e32 := cameraBinary(32)
	_, e64 := cameraBinary(64)
	notice, e := cameraPayload.ReadFile("camera_payload/UPSTREAM-NOTICES.txt")
	return e32 == nil && e64 == nil && e == nil && len(notice) > 0
}
