package main

// *********************************************************************************
// IMPORTS
// *********************************************************************************
import (
	"bytes"
	"encoding/binary"
	"math"
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

// *********************************************************************************
// CONSTANTS
// *********************************************************************************
const (
	beepSampleRate = 44100
	beepVolume     = 0.25 // 0..1
	beepFadeMs     = 5    // fade in/out to avoid clicks
)

var (
	audioOnce sync.Once
	audioCtx  *oto.Context
)

// *********************************************************************************
// initAudio() : lazy init, audioCtx stays nil when no sound device is available
// *********************************************************************************
func initAudio() {
	audioOnce.Do(func() {
		ctx, ready, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate:   beepSampleRate,
			ChannelCount: 1,
			Format:       oto.FormatSignedInt16LE,
		})
		if err != nil {
			return
		}
		<-ready
		audioCtx = ctx
	})
}

// *********************************************************************************
// playBeep() : plays a sine wave, returns when finished (BASIC "BEEP f,ms")
// *********************************************************************************
func playBeep(freq, ms float64) {
	if ms <= 0 {
		return
	}
	initAudio()
	if audioCtx == nil { // no audio: keep the timing anyway
		time.Sleep(time.Duration(ms) * time.Millisecond)
		return
	}

	n := int(beepSampleRate * ms / 1000)
	fade := beepSampleRate * beepFadeMs / 1000
	buf := new(bytes.Buffer)
	for i := 0; i < n; i++ {
		amp := beepVolume
		if i < fade {
			amp *= float64(i) / float64(fade)
		} else if n-i < fade {
			amp *= float64(n-i) / float64(fade)
		}
		v := amp * math.Sin(2*math.Pi*freq*float64(i)/beepSampleRate)
		binary.Write(buf, binary.LittleEndian, int16(v*32767))
	}

	player := audioCtx.NewPlayer(bytes.NewReader(buf.Bytes()))
	player.Play()
	for player.IsPlaying() {
		time.Sleep(5 * time.Millisecond)
	}
	player.Close()
}