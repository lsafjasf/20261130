package fxsend_test

import (
	"fmt"

	"github.com/lsafjasf/20261130/fxsend"
)

func ExampleNewSend() {
	const sampleRate = 48000

	// At frame 24000 (0.5 s) move the send from pre-fader to post-fader.
	// The migration lasts 480 frames = 10 ms, so the effect input ramps
	// instead of stepping and the reverb tail is not perturbed.
	tl := fxsend.Timeline{
		Fader: []fxsend.GainPoint{{0, 0.5}},
		Send:  []fxsend.GainPoint{{0, 0.8}},
		Mode:  []fxsend.ModePoint{{24000, fxsend.PostFader}},
	}
	send := fxsend.NewSend(tl, fxsend.Config{
		InitialMode:     fxsend.PreFader,
		InitialFader:    0.5,
		InitialSend:     0.8,
		MigrationFrames: sampleRate / 100,
		Effect:          fxsend.NewReverb(fxsend.DefaultReverbConfig(sampleRate)),
	})

	dry := make([]float32, 256)
	for i := range dry {
		dry[i] = 1
	}
	wet := make([]float32, 256)
	effectOut := make([]float32, 256)
	send.Process(dry, wet, effectOut)

	// Before the switch the pre-fader tap is unaffected by the 0.5 fader:
	// wet = 1 * 0.8.
	fmt.Printf("wet[0]=%.2f frame=%d\n", wet[0], send.Frame())
	// Output:
	// wet[0]=0.80 frame=256
}
