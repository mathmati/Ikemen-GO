//go:build js

package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"runtime"
	"syscall/js"

	"github.com/ikemen-engine/beep/v2"
)

// The decoder has its own WASM heap. Only the source and one stereo buffer
// need to cross the boundary, even for a long song.
type moduleStream struct {
	lib              js.Value
	ctx, pcm         int
	position, length int
	buf              [audioOutLen * 4]byte
	err              error
}

func (s *moduleStream) bytes(ptr, size int) js.Value {
	// A decoder allocation may grow the memory and invalidate an earlier view.
	return js.Global().Get("Uint8Array").New(s.lib.Get("memory").Get("buffer"), ptr, size)
}

func xmpDecode(f io.ReadSeekCloser) (beep.StreamSeekCloser, beep.Format, error) {
	lib := js.Global().Get("__ikemenXmp")
	if !lib.Truthy() {
		return nil, beep.Format{}, Error("module music requires a Web build with WEB_XMP=1")
	}
	const limit = 32 << 20
	src, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, beep.Format{}, err
	}
	if len(src) == 0 || len(src) > limit {
		return nil, beep.Format{}, Error("invalid module size (maximum 32 MiB)")
	}
	s := &moduleStream{lib: lib, ctx: lib.Call("xmp_create_context").Int()}
	if s.ctx == 0 {
		return nil, beep.Format{}, Error("cannot create module player")
	}
	data := lib.Call("malloc", len(src)).Int()
	if data == 0 {
		lib.Call("xmp_free_context", s.ctx)
		return nil, beep.Format{}, Error("cannot allocate module memory")
	}
	js.CopyBytesToJS(s.bytes(data, len(src)), src)
	status := lib.Call("xmp_load_module_from_memory", s.ctx, data, len(src)).Int()
	lib.Call("free", data)
	if status != 0 {
		lib.Call("xmp_free_context", s.ctx)
		return nil, beep.Format{}, fmt.Errorf("module decode failed (%d)", status)
	}
	if lib.Call("xmp_start_player", s.ctx, audioFrequency, 0).Int() != 0 {
		lib.Call("xmp_release_module", s.ctx)
		lib.Call("xmp_free_context", s.ctx)
		return nil, beep.Format{}, Error("cannot start module player")
	}
	s.length = int(int64(lib.Call("duration_ms", s.ctx).Int()) * audioFrequency / 1000)
	s.pcm = lib.Call("malloc", len(s.buf)).Int()
	if s.pcm == 0 || s.length <= 0 {
		s.Close()
		return nil, beep.Format{}, Error("module has no playable sequence or insufficient memory")
	}
	f.Close()
	// BGM replacement can drop a stream without explicitly closing it.
	runtime.SetFinalizer(s, func(player *moduleStream) { player.Close() })
	return s, beep.Format{SampleRate: audioFrequency, NumChannels: 2, Precision: 2}, nil
}

func (s *moduleStream) Stream(samples [][2]float64) (int, bool) {
	if s.ctx == 0 || s.err != nil || s.position >= s.length {
		return 0, false
	}
	// The engine's StreamLooper owns repeats and exact end positions.
	n := min(len(samples), s.length-s.position)
	for start := 0; start < n; {
		frames := min(n-start, audioOutLen)
		if status := s.lib.Call("xmp_play_buffer", s.ctx, s.pcm, frames*4, 0).Int(); status != 0 {
			s.err = fmt.Errorf("module playback failed (%d)", status)
			return start, start > 0
		}
		js.CopyBytesToGo(s.buf[:frames*4], s.bytes(s.pcm, frames*4))
		for i := 0; i < frames; i++ {
			samples[start+i][0] = float64(int16(binary.LittleEndian.Uint16(s.buf[4*i:]))) / 32768
			samples[start+i][1] = float64(int16(binary.LittleEndian.Uint16(s.buf[4*i+2:]))) / 32768
		}
		s.position += frames
		start += frames
	}
	return n, true
}

func (s *moduleStream) Err() error    { return s.err }
func (s *moduleStream) Len() int      { return s.length }
func (s *moduleStream) Position() int { return s.position }

func (s *moduleStream) Seek(frame int) error {
	if s.ctx == 0 || frame < 0 || frame > s.length {
		return Error("invalid module seek")
	}
	// Flush any partial mixer frame before changing the play position.
	s.lib.Call("xmp_play_buffer", s.ctx, 0, 0, 0)
	if frame == 0 {
		s.lib.Call("xmp_restart_module", s.ctx)
	} else if frame < s.length {
		ms := int(int64(frame) * 1000 / audioFrequency)
		if s.lib.Call("xmp_seek_time_frame", s.ctx, ms).Int() < 0 {
			return Error("module seek failed")
		}
	}
	s.position = frame
	s.err = nil
	return nil
}

func (s *moduleStream) Close() error {
	if s.ctx != 0 {
		s.lib.Call("xmp_end_player", s.ctx)
		s.lib.Call("xmp_release_module", s.ctx)
		s.lib.Call("xmp_free_context", s.ctx)
		s.lib.Call("free", s.pcm)
		s.ctx, s.pcm = 0, 0
	}
	return nil
}
