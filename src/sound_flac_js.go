//go:build js

// FLAC decoding (beep/v2/flac -> mewkiz/flac -> mewkiz/pkg) does not compile
// for js/wasm, and FLAC background music is rare in content. This stub keeps
// sound.go compiling; streamed mp3/ogg/wav and MIDI cover browser audio.
// Mirrors the module-music stub in sound_xm_js.go.
package main

import (
	"io"

	"github.com/gopxl/beep/v2"
)

func flacDecode(f io.ReadSeekCloser) (beep.StreamSeekCloser, beep.Format, error) {
	return nil, beep.Format{}, Error("FLAC audio is not supported in the browser build")
}
