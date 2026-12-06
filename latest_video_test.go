package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"sync"
	"testing"
	"time"
)

func TestLatestVideoDropsBacklog(t *testing.T) {
	v := newLatestVideo(4)
	back := make([]byte, 4)
	for i := 1; i <= 10000; i++ {
		binary.LittleEndian.PutUint32(back, uint32(i))
		back = v.publish(back, time.Now())
	}
	dst := make([]byte, 4)
	seq, _, ok := v.read(dst, 0)
	if !ok || seq != 10000 || binary.LittleEndian.Uint32(dst) != 10000 {
		t.Fatal(seq, dst, ok)
	}
	v.invalidate()
	if _, _, ok := v.read(dst, seq); ok {
		t.Fatal("invalid frame returned")
	}
}
func TestDrainVideoCompleteFrames(t *testing.T) {
	v := newLatestVideo(3)
	err := drainVideo(bytes.NewReader([]byte{1, 2, 3, 4, 5, 6, 7}), v, 3)
	dst := make([]byte, 3)
	seq, _, ok := v.read(dst, 0)
	if err != io.ErrUnexpectedEOF || seq != 2 || !ok || !bytes.Equal(dst, []byte{4, 5, 6}) {
		t.Fatal(err, seq, dst, ok)
	}
}
func TestLatestVideoConcurrent(t *testing.T) {
	v := newLatestVideo(4096)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		back := make([]byte, 4096)
		for i := 1; i < 2000; i++ {
			for j := range back {
				back[j] = byte(i)
			}
			back = v.publish(back, time.Now())
		}
	}()
	dst := make([]byte, 4096)
	var seen uint64
	for i := 0; i < 2000; i++ {
		seq, _, ok := v.read(dst, seen)
		if ok {
			if seq < seen {
				t.Fatal("sequence reversed")
			}
			for _, b := range dst {
				if b != byte(seq) {
					t.Fatal("torn frame")
				}
			}
			seen = seq
		}
	}
	wg.Wait()
	seq, _, ok := v.read(dst, seen)
	if !ok || seq != 1999 {
		t.Fatal(seq)
	}
}
