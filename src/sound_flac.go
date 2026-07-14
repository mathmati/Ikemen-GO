//go:build !js

// FLAC decoding is confined to non-js builds: beep/v2/flac pulls in the
// mewkiz/flac -> mewkiz/pkg chain, which does not compile for GOOS=js. See
// sound_flac_js.go for the browser stub.
package main

import (
	"io"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
)

func flacDecode(f io.ReadSeekCloser) (beep.StreamSeekCloser, beep.Format, error) {
	return flac.Decode(f)
}
