//go:build cgo && !tinygo

package lib

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"contin/interp"
	"github.com/gen2brain/malgo"
)

var audio struct {
	mu     sync.Mutex
	ctx    *malgo.AllocatedContext
	device *malgo.Device
	phase  float64
	freq   float64
	amp    float64
}

func registerMiniAudio(h *interp.Host) {
	h.Def("audio_init", func(args []interp.Value) interp.Thunk {
		k := args[len(args)-1]
		audio.mu.Lock()
		defer audio.mu.Unlock()
		if audio.ctx != nil {
			return h.Cont(k, interp.Null{})
		}
		ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
		if err != nil {
			return h.Fail(err)
		}
		cfg := malgo.DefaultDeviceConfig(malgo.Playback)
		cfg.Playback.Format = malgo.FormatF32
		cfg.Playback.Channels = 1
		cfg.SampleRate = 44100
		audio.freq = 440
		audio.amp = 0.2
		onRecv := func(_, output []byte, framecount uint32) {
			audio.mu.Lock()
			freq, amp, phase := audio.freq, audio.amp, audio.phase
			audio.mu.Unlock()
			n := int(framecount)
			inc := 2 * math.Pi * freq / 44100
			for i := 0; i < n; i++ {
				s := float32(math.Sin(phase) * amp)
				phase += inc
				binary.LittleEndian.PutUint32(output[i*4:], math.Float32bits(s))
			}
			audio.mu.Lock()
			audio.phase = phase
			audio.mu.Unlock()
		}
		dev, err := malgo.InitDevice(ctx.Context, cfg, malgo.DeviceCallbacks{Data: onRecv})
		if err != nil {
			ctx.Uninit()
			ctx.Free()
			return h.Fail(err)
		}
		if err := dev.Start(); err != nil {
			dev.Uninit()
			ctx.Uninit()
			ctx.Free()
			return h.Fail(err)
		}
		audio.ctx = ctx
		audio.device = dev
		h.Defer(func() { audioShutdown() })
		return h.Cont(k, interp.Null{})
	})

	h.Def("audio_tone", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("audio_tone: freq, [amp], k"))
		}
		k := args[len(args)-1]
		freq := argNum(args[0], 440)
		amp := 0.2
		if len(args) >= 3 {
			amp = argNum(args[1], 0.2)
		}
		audio.mu.Lock()
		audio.freq = freq
		audio.amp = amp
		audio.mu.Unlock()
		return h.Cont(k, interp.Null{})
	})

	h.Def("audio_silence", func(args []interp.Value) interp.Thunk {
		audio.mu.Lock()
		audio.amp = 0
		audio.mu.Unlock()
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("audio_beep", func(args []interp.Value) interp.Thunk {
		// audio_beep(freq, ms, k) — set tone, wait, silence, then k
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("audio_beep: freq, ms, k"))
		}
		freq := argNum(args[0], 440)
		ms := argNum(args[1], 200)
		k := args[len(args)-1]
		audio.mu.Lock()
		audio.freq = freq
		audio.amp = 0.2
		audio.mu.Unlock()
		time.Sleep(time.Duration(ms) * time.Millisecond)
		audio.mu.Lock()
		audio.amp = 0
		audio.mu.Unlock()
		return h.Cont(k, interp.Null{})
	})

	h.Def("audio_uninit", func(args []interp.Value) interp.Thunk {
		audioShutdown()
		return h.Cont(args[len(args)-1], interp.Null{})
	})
}

func audioShutdown() {
	audio.mu.Lock()
	defer audio.mu.Unlock()
	if audio.device != nil {
		audio.device.Uninit()
		audio.device = nil
	}
	if audio.ctx != nil {
		audio.ctx.Uninit()
		audio.ctx.Free()
		audio.ctx = nil
	}
}
