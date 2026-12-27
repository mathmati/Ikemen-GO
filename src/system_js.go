//go:build js

// Browser (js/wasm) windowing backend over an HTML canvas.
// The canvas element must exist in the host page with id "ikemen-canvas".
package main

import (
	"fmt"
	"image"
	"sync"
	"syscall/js"
	"time"
)

const jsCanvasID = "ikemen-canvas"

type jsEvent struct {
	kind   int // 0 = keydown, 1 = keyup, 2 = text, 3 = focus lost
	key    Key
	mod    ModifierKey
	text   string
	x, y   int32
	button int
}

type Window struct {
	canvas          js.Value
	fullscreen      bool
	closeflag       bool
	renderingPaused bool

	// requestAnimationFrame present/yield machinery (see SwapBuffers)
	rafCh chan struct{}
	rafCb js.Func
	wdCb  js.Func

	// last time (UnixNano) the smoothed FPS was mirrored to window.__ikemenFPS
	fpsLastReport uint64

	// browser event queue, filled by JS listeners, drained in pollEvents
	evMu        sync.Mutex
	events      []jsEvent
	jsFuncs     []js.Func
	mouseInside bool
}

func (s *System) newWindow(w, h int) (*Window, error) {
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		return nil, fmt.Errorf("no DOM document available")
	}
	canvas := doc.Call("getElementById", jsCanvasID)
	if !canvas.Truthy() {
		return nil, fmt.Errorf("canvas element with id %q not found", jsCanvasID)
	}

	// CSS handles letterboxing independently of the game's resolution.
	canvas.Set("width", w)
	canvas.Set("height", h)

	_, forceWindowed := sys.cmdFlags["-windowed"]
	fullscreen := s.cfg.Video.Fullscreen && !forceWindowed

	doc.Set("title", s.cfg.Config.WindowTitle)
	window := &Window{
		canvas:     canvas,
		fullscreen: fullscreen,
		rafCh:      make(chan struct{}, 1),
	}

	window.rafCb = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		select {
		case window.rafCh <- struct{}{}:
		default:
		}
		return nil
	})
	// Watchdog twin of rafCb: fires via setTimeout when the browser withholds
	// animation frames (occluded window, background-tab throttling) so the
	// engine degrades to a slow tick instead of freezing in SwapBuffers.
	window.wdCb = js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		select {
		case window.rafCh <- struct{}{}:
		default:
		}
		return nil
	})

	window.registerEventListeners()

	for i := range input.controllers {
		input.controllerstate[i] = &ControllerState{Buttons: make(map[int]byte)}
	}

	return window, nil
}

// Hooks keyboard and clipboard events into the
// window's event queue.
func (w *Window) registerEventListeners() {
	global := js.Global()

	push := func(ev jsEvent) {
		w.evMu.Lock()
		w.events = append(w.events, ev)
		w.evMu.Unlock()
	}

	keydown := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		code := e.Get("code").String()
		key := jsCodeToKey(code)
		mod := modifierFromEvent(e)
		if key != KeyUnknown {
			// Keep the browser from scrolling/stealing game keys, but let
			// browser-level shortcuts (F5/F11/F12, Ctrl/Meta combos) through.
			if (mod&(KModCtrl|KModGui)) == 0 && code != "F5" && code != "F11" && code != "F12" {
				e.Call("preventDefault")
			}
			if !e.Get("repeat").Truthy() {
				push(jsEvent{kind: 0, key: key, mod: mod})
			}
		}
		// Printable characters feed text entry (SDL TextInputEvent equivalent)
		if ch := e.Get("key").String(); len([]rune(ch)) == 1 && (mod&(KModCtrl|KModAlt|KModGui)) == 0 {
			push(jsEvent{kind: 2, text: ch})
		}
		return nil
	})
	keyup := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		key := jsCodeToKey(e.Get("code").String())
		if key != KeyUnknown {
			push(jsEvent{kind: 1, key: key, mod: modifierFromEvent(e)})
		}
		return nil
	})
	paste := js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		e := args[0]
		if cd := e.Get("clipboardData"); cd.Truthy() {
			if text := cd.Call("getData", "text").String(); text != "" {
				push(jsEvent{kind: 2, text: text})
			}
		}
		e.Call("preventDefault")
		return nil
	})

	blur := js.FuncOf(func(js.Value, []js.Value) interface{} {
		push(jsEvent{kind: 3})
		return nil
	})
	opts := map[string]any{"signal": global.Get("__ikemenEventSignal")}
	global.Call("addEventListener", "keydown", keydown, opts)
	global.Call("addEventListener", "keyup", keyup, opts)
	global.Call("addEventListener", "paste", paste, opts)
	global.Call("addEventListener", "blur", blur, opts)
	w.jsFuncs = append(w.jsFuncs, keydown, keyup, paste, blur)
	for i, name := range []string{"pointermove", "pointerdown", "pointerup", "wheel", "pointerleave"} {
		handler := js.FuncOf(func(_ js.Value, args []js.Value) interface{} {
			e := args[0]
			if e.Get("pointerType").String() == "touch" {
				return nil
			}
			box := w.canvas.Call("getBoundingClientRect")
			width, height := box.Get("width").Float(), box.Get("height").Float()
			if width <= 0 || height <= 0 {
				return nil
			}
			cw, ch := w.GetSize()
			ev := jsEvent{kind: 4 + i, x: int32(e.Get("offsetX").Float() * float64(cw) / width), y: int32(e.Get("offsetY").Float() * float64(ch) / height)}
			if i == 1 || i == 2 {
				ev.button = e.Get("button").Int()
				if ev.button == 1 || ev.button == 2 {
					ev.button = 3 - ev.button
				}
			}
			if i == 3 {
				if dy := e.Get("deltaY").Float(); dy != 0 {
					if dy > 0 {
						ev.button = -1
					} else {
						ev.button = 1
					}
				}
				e.Call("preventDefault")
			}
			push(ev)
			return nil
		})
		w.canvas.Call("addEventListener", name, handler, opts)
		w.jsFuncs = append(w.jsFuncs, handler)
	}
}

// WebGL presents the frame when the engine yields to the browser.
func (w *Window) SwapBuffers() {
	// Drain any stale tick left by a late rAF/watchdog pair last frame.
	select {
	case <-w.rafCh:
	default:
	}
	rafID := js.Global().Call("requestAnimationFrame", w.rafCb)
	timerID := js.Global().Call("setTimeout", w.wdCb, 250)
	<-w.rafCh
	js.Global().Call("cancelAnimationFrame", rafID)
	js.Global().Call("clearTimeout", timerID)
}

func (w *Window) SetIcon(icon []image.Image) {
	// No window icon in a browser context.
}

func (w *Window) SetSwapInterval(interval int) {
	// requestAnimationFrame paces presentation; nothing to configure.
}

func (w *Window) GetSize() (int, int) {
	return w.canvas.Get("width").Int(), w.canvas.Get("height").Int()
}

func (w *Window) GetDrawablePixelSize() (int32, int32) {
	width, height := w.GetSize()
	return int32(width), int32(height)
}
func (w *Window) ResizeWindowed(width, height int) {
	w.canvas.Set("width", width)
	w.canvas.Set("height", height)
}
func (w *Window) MouseInside() bool { return w.mouseInside }

// Browser chrome and IME positioning are managed by the host.
func (w *Window) SetBordered(bool)          {}
func (w *Window) SetTextInputRect([4]int32) {}

func (w *Window) GetClipboardString() string {
	// navigator.clipboard is async-only; paste events feed the text editor instead.
	return ""
}

func (w *Window) toggleFullscreen() {
	if toggle := js.Global().Get("__ikemenToggleFullscreen"); toggle.Truthy() {
		toggle.Invoke()
	}
}

func (w *Window) UpdateDebugFPS() {
	// Mirror of the SDL implementation using time.Now (nanosecond ticks).
	now := uint64(time.Now().UnixNano())
	const freq = float32(1e9)
	diff := float32(now - sys.gameFPSprevcount)

	if diff > 0 {
		instantFPS := freq / diff
		// Use an EMA to apply smoothing
		sys.gameFPS = (sys.gameFPS * 0.95) + (instantFPS * 0.05)
	}

	sys.gameFPSprevcount = now

	// Mirror the smoothed FPS to JS once a second for test harnesses/debugging.
	if now-w.fpsLastReport >= 1e9 {
		w.fpsLastReport = now
		js.Global().Set("__ikemenFPS", float64(sys.gameFPS))
	}
}

func (w *Window) pollEvents() {
	if sys.keyInput != KeyUnknown && !sys.keyState[sys.keyInput] && sys.keyInputFrame != sys.frameCounter {
		sys.keyInput = KeyUnknown
	}
	w.evMu.Lock()
	events := w.events
	w.events = nil
	w.evMu.Unlock()

	for _, ev := range events {
		switch ev.kind {
		case 0:
			OnKeyPressed(ev.key, ev.mod)
		case 1:
			OnKeyReleased(ev.key, ev.mod)
		case 2:
			if sys.textInput.active {
				sys.textInput.keyboard = true
				sys.textInput.composition = ""
				sys.textInput.insert(ev.text)
			}
		case 3:
			// A key released in another tab won't generate a keyup here.
			clear(sys.keyState)
			sys.keyInput = KeyUnknown
			sys.netMenuEscapeHeld = false
			sys.mouse.release()
		case 4, 5, 6, 7:
			sys.mouse.x, sys.mouse.y = ev.x, ev.y
			w.mouseInside = true
			switch ev.kind {
			case 4:
				sys.mouse.active, sys.mouse.motion = true, true
			case 5, 6:
				if ev.button >= 0 && ev.button < len(sys.mouse.down) {
					if ev.kind == 5 && !sys.mouse.down[ev.button] {
						sys.mouse.clicked[ev.button] = true
						sys.mouse.active = true
					}
					sys.mouse.down[ev.button] = ev.kind == 5
				}
			case 7:
				sys.mouse.active = true
				sys.mouse.wheel[1] += int32(ev.button)
			}
		case 8:
			w.mouseInside = false
			sys.mouse.release()
		}
	}

	w.fullscreen = js.Global().Get("document").Get("fullscreenElement").Truthy()
	pollGamepads()
	sys.pollDevices()
	sys.textInput.releaseInputs()
	if w.mouseInside {
		cursor := "none"
		if sys.mouse.systemCursor(w.fullscreen) {
			cursor = "default"
		}
		style := w.canvas.Get("style")
		if style.Get("cursor").String() != cursor {
			style.Set("cursor", cursor)
		}
	}
}

func (w *Window) Focused() bool {
	return js.Global().Get("document").Call("hasFocus").Bool()
}

func (w *Window) shouldClose() bool {
	return w.closeflag
}

func (w *Window) Close() {
	for i, name := range []string{"keydown", "keyup", "paste", "blur"} {
		js.Global().Call("removeEventListener", name, w.jsFuncs[i])
		w.jsFuncs[i].Release()
	}
	for i, name := range []string{"pointermove", "pointerdown", "pointerup", "wheel", "pointerleave"} {
		w.canvas.Call("removeEventListener", name, w.jsFuncs[i+4])
		w.jsFuncs[i+4].Release()
	}
	w.jsFuncs = nil
	w.rafCb.Release()
	w.wdCb.Release()
}

// GLCreateContext and GLMakeCurrent exist so the "OpenGL"-named renderer
// path in system.go compiles; the WebGL2 context is owned by the renderer.
func (w *Window) GLCreateContext() (interface{}, error) {
	return nil, nil
}

func (w *Window) GLMakeCurrent(ctx interface{}) error {
	return nil
}
