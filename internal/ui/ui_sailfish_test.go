// Copyright 2026 The Ebitengine Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build linux && sailfish

// Tests of the sailfish user interface that need no OpenGL: frames inline on
// the host's render thread (inlineFrames), the frame thread's bookkeeping
// for reads of pixels (offFrameThread), the start of the game before the
// first frame and the error a frame ends the game with. A graphics driver
// that draws nothing stands in for OpenGL. They run on Linux with the
// sailfish tag, natively (the fork's CI) or as a test binary built
// elsewhere and run on Linux:
//
//	CGO_ENABLED=0 GOOS=linux go test -tags sailfish ./internal/ui

package ui

import (
	"errors"
	"image"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2/internal/atlas"
	"github.com/hajimehoshi/ebiten/v2/internal/color"
	"github.com/hajimehoshi/ebiten/v2/internal/graphics"
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver"
	"github.com/hajimehoshi/ebiten/v2/internal/shaderir"
)

// noGraphics is a graphics driver that draws nothing. Its images answer a
// read with the byte 0x5a and record the thread the read ran on.
type noGraphics struct {
	nextID int

	mu          sync.Mutex
	readThreads []int
}

func (g *noGraphics) Initialize() error                  { return nil }
func (g *noGraphics) ColorSpace() color.ColorSpace       { return color.ColorSpaceSRGB }
func (g *noGraphics) Begin() error                       { return nil }
func (g *noGraphics) End(graphicsdriver.FlushMode) error { return nil }
func (g *noGraphics) SetTransparent(bool)                {}
func (g *noGraphics) SetVertices([]float32, []uint32) error {
	return nil
}
func (g *noGraphics) NewImage(int, int) (graphicsdriver.Image, error) {
	g.nextID++
	return &noImage{g: g, id: graphicsdriver.ImageID(g.nextID)}, nil
}
func (g *noGraphics) NewScreenFramebufferImage(w, h int) (graphicsdriver.Image, error) {
	return g.NewImage(w, h)
}
func (g *noGraphics) SetVsyncEnabled(bool)      {}
func (g *noGraphics) NeedsClearingScreen() bool { return true }
func (g *noGraphics) MaxImageSize() int         { return 4096 }
func (g *noGraphics) NewShader(*shaderir.Program) (graphicsdriver.Shader, error) {
	g.nextID++
	return noShader(g.nextID), nil
}
func (g *noGraphics) DrawTriangles(graphicsdriver.ImageID, [graphics.ShaderSrcImageCount]graphicsdriver.ImageID, graphicsdriver.ShaderID, []graphicsdriver.DstRegion, int, graphicsdriver.Blend, []uint32) error {
	return nil
}

// threads returns the threads reads ran on so far.
func (g *noGraphics) threads() []int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]int(nil), g.readThreads...)
}

type noImage struct {
	g  *noGraphics
	id graphicsdriver.ImageID
}

func (i *noImage) ID() graphicsdriver.ImageID { return i.id }
func (i *noImage) Dispose()                   {}
func (i *noImage) WritePixels([]graphicsdriver.PixelsArgs) error {
	return nil
}
func (i *noImage) ReadPixels(args []graphicsdriver.PixelsArgs) error {
	i.g.mu.Lock()
	i.g.readThreads = append(i.g.readThreads, syscall.Gettid())
	i.g.mu.Unlock()
	for _, a := range args {
		for j := range a.Pixels {
			a.Pixels[j] = 0x5a
		}
	}
	return nil
}

type noShader int

func (s noShader) ID() graphicsdriver.ShaderID { return graphicsdriver.ShaderID(s) }
func (s noShader) Dispose()                    {}

// countingRenderer counts the frames asked of the host.
type countingRenderer struct {
	requests atomic.Int32
}

func (r *countingRenderer) SetExplicitRenderingMode(bool) {}
func (r *countingRenderer) RequestRenderIfNeeded()        { r.requests.Add(1) }

// testGame calls layout, if set, in every frame, from Layout.
type testGame struct {
	u       *UserInterface
	layouts int
	layout  func()
}

func (g *testGame) NewOffscreenImage(w, h int) *Image {
	return g.u.NewImage(w, h, atlas.ImageTypeRegular)
}
func (g *testGame) NewScreenImage(w, h int) *Image {
	return g.u.NewImage(w, h, atlas.ImageTypeScreen)
}
func (g *testGame) Layout(w, h float64) (float64, float64) {
	g.layouts++
	if g.layout != nil {
		g.layout()
	}
	return w, h
}
func (g *testGame) UpdateInputState(fn func(*InputState))     { fn(&InputState{}) }
func (g *testGame) Update() error                             { return nil }
func (g *testGame) DrawOffscreen() error                      { return nil }
func (g *testGame) DrawFinalScreen(float64, float64, float64) {}

// newTestUI is a user interface of its own, which asks a countingRenderer
// for its frames (rendering on demand, as gift's host does).
func newTestUI(t *testing.T) (*UserInterface, *countingRenderer) {
	t.Helper()
	u, err := newUserInterface()
	if err != nil {
		t.Fatal(err)
	}
	r := &countingRenderer{}
	u.SetRenderer(r)
	u.SetFPSMode(FPSModeVsyncOffMinimum)
	u.SetOutsideSize(32, 24)
	return u, r
}

// onOtherThread runs f on a thread other than the caller's, which must be
// locked to its thread, and returns f's result.
func onOtherThread[T any](f func() T) T {
	ch := make(chan T)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		ch <- f()
	}()
	return <-ch
}

// processEnv names the test a process of the test binary runs alone; see
// inOwnProcess.
const processEnv = "EBITENGINE_SAILFISH_TEST_PROCESS"

// inOwnProcess runs the calling test in a process of its own and reports
// whether the caller is that process: a game runs once in a process
// (vmguest.MarkGuest), and the graphics state of a game is global. The
// parent fails the test when the child does and returns false.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv(processEnv) == t.Name() {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v", "-test.timeout=60s")
	cmd.Env = append(os.Environ(), processEnv+"="+t.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s in its own process: %v\n%s", t.Name(), err, out)
	}
	if !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("%s in its own process did not pass:\n%s", t.Name(), out)
	}
	return false
}

func TestSailfishPlatform(t *testing.T) {
	if !inlineFrames {
		t.Error("inlineFrames is false, want true: frames run on the host's render thread")
	}
	if !IsScreenTransparentAvailable() {
		t.Error("IsScreenTransparentAvailable() = false, want true: the host composites the screen")
	}
	if enterInlineFrame == nil || leaveInlineFrame == nil || offFrameThread == nil {
		t.Error("the frame thread's bookkeeping is not set up")
	}
}

func TestSailfishOffFrameThread(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u, r := newTestUI(t)

	// Between frames every thread is off the frame thread. Asking for the
	// frame is runInFrame's, after the read is queued, not this check's.
	if !offFrameThread(u) {
		t.Error("between frames: offFrameThread = false, want true")
	}

	enterInlineFrame()
	if got, want := inlineFrameThread.Load(), int64(syscall.Gettid()); got != want {
		t.Errorf("in a frame: inlineFrameThread = %d, want the caller's thread %d", got, want)
	}
	if offFrameThread(u) {
		t.Error("in a frame, on its thread: offFrameThread = true, want false")
	}
	if !onOtherThread(func() bool { return offFrameThread(u) }) {
		t.Error("in a frame, on another thread: offFrameThread = false, want true")
	}
	if got := r.requests.Load(); got != 0 {
		t.Errorf("the check asked for %d frames, want none", got)
	}
	leaveInlineFrame()

	if got := inlineFrameThread.Load(); got != 0 {
		t.Errorf("after the frame: inlineFrameThread = %d, want 0", got)
	}
	if !offFrameThread(u) {
		t.Error("after the frame, on the frame's thread: offFrameThread = false, want true")
	}
}

// TestSailfishFirstFrameCreatesTheDriver: RunWithoutMainLoop starts the game
// at once but leaves the graphics driver to the first frame, on the host's
// render thread; a frame's error ends the game, and every later frame
// returns the same error without running.
func TestSailfishFirstFrameCreatesTheDriver(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	u, _ := newTestUI(t)
	game := &testGame{u: u}

	if err := u.Update(); err != nil {
		t.Fatalf("Update before RunWithoutMainLoop: %v, want nil", err)
	}

	// DirectX is refused by the sailfish driver creator: the first frame's
	// attempt to create the driver fails, without OpenGL.
	u.RunWithoutMainLoop(game, &RunOptions{GraphicsLibrary: GraphicsLibraryDirectX, ScreenTransparent: true})
	if !u.isRunning() {
		t.Error("after RunWithoutMainLoop: not running, want running (a read of pixels waits for the first frame)")
	}
	if u.context == nil || !u.context.screenTransparent {
		t.Error("after RunWithoutMainLoop: no context with a transparent screen")
	}
	if u.graphicsDriver != nil {
		t.Error("after RunWithoutMainLoop: a graphics driver, want none before the first frame")
	}

	err := u.Update()
	if err == nil || !strings.Contains(err.Error(), "DirectX") {
		t.Fatalf("the first frame: %v, want the driver creator's error about DirectX", err)
	}
	if u.isRunning() {
		t.Error("after the error: running, want not running")
	}
	select {
	case <-u.graphicsLibraryInitCh:
		t.Error("after the error: the graphics library is marked initialized")
	default:
	}
	for i := range 3 {
		if err2 := u.Update(); err2 != err {
			t.Errorf("frame %d after the error: %v, want the first error", i+2, err2)
		}
	}
	if game.layouts != 0 {
		t.Errorf("the game was laid out %d times, want 0", game.layouts)
	}
}

// TestSailfishUnswappedFramesDoNotSleep flushes frames that are not swapped,
// as a frame that draws nothing is not (a touch that changes nothing): such
// a frame must return at once, because the host waits for it on its render
// thread. Without framesPacedByHost every one after the first slept until a
// sixtieth of a second after the one before, which on a Jolla Phone (90 Hz)
// pushed the host's next frame past its vsync.
func TestSailfishUnswappedFramesDoNotSleep(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !framesPacedByHost {
		t.Error("framesPacedByHost is false, want true: the host paces the frames")
	}

	u, _ := newTestUI(t)
	game := &testGame{u: u}
	u.RunWithoutMainLoop(game, &RunOptions{})
	driver := &noGraphics{}
	u.graphicsDriver = driver

	const frames = 6
	start := time.Now()
	var slowest time.Duration
	for i := range frames {
		s := time.Now()
		if err := u.context.flushCommandsAndWait(false, driver, true, 90); err != nil {
			t.Fatalf("frame %d: %v", i+1, err)
		}
		slowest = max(slowest, time.Since(s))
	}
	t.Logf("%d frames that are not swapped: %v, the slowest %v", frames, time.Since(start), slowest)
	// Flushing nothing takes far less than a millisecond; a sleep about
	// 16.7 ms.
	if slowest > 8*time.Millisecond {
		t.Errorf("the slowest of %d frames that are not swapped took %v, want none near a sixtieth of a second", frames, slowest)
	}
}

// TestSailfishInlineFrames runs frames on the test's thread with a driver
// that draws nothing: a read of pixels before the first frame waits for it,
// a read on the frame's thread is done at once, a read from another thread
// during a frame is done in the next frame, and every read reaches the
// driver on the frame's thread. A panic in a frame becomes the error, which
// every later frame returns.
func TestSailfishInlineFrames(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	frameThread := syscall.Gettid()

	u, r := newTestUI(t)
	game := &testGame{u: u}
	u.RunWithoutMainLoop(game, &RunOptions{ScreenTransparent: true})
	// The driver the first frame would create from the host's context.
	driver := &noGraphics{}
	u.graphicsDriver = driver

	img := u.NewImage(4, 4, atlas.ImageTypeRegular)
	pixels := make([]byte, 4*4*4)
	img.WritePixels(pixels, image.Rect(0, 0, 4, 4))

	// read reads img on a thread of its own; the channel is closed when
	// the read returns.
	read := func(buf []byte) <-chan struct{} {
		done := make(chan struct{})
		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			defer close(done)
			img.ReadPixels(buf, image.Rect(0, 0, 4, 4))
		}()
		return done
	}
	waitForRequests := func(n int32) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for r.requests.Load() < n {
			if time.Now().After(deadline) {
				t.Fatalf("%d frames requested, want %d", r.requests.Load(), n)
			}
			time.Sleep(time.Millisecond)
		}
		// The read is queued before its frame is asked for, so it is
		// there for the next frame.
	}

	// A read before the first frame waits for it.
	before := make([]byte, 4*4*4)
	beforeDone := read(before)
	waitForRequests(1)
	select {
	case <-beforeDone:
		t.Fatal("a read before the first frame returned before the frame")
	default:
	}

	var during []byte
	var duringDone <-chan struct{}
	game.layout = func() {
		if got := inlineFrameThread.Load(); got != int64(frameThread) {
			t.Errorf("in the frame: inlineFrameThread = %d, want the frame's thread %d", got, frameThread)
		}
		if duringDone != nil {
			return
		}
		// On the frame's thread: done at once (it would deadlock
		// otherwise, waiting for a frame that cannot come).
		now := make([]byte, 4*4*4)
		img.ReadPixels(now, image.Rect(0, 0, 4, 4))
		if err := u.error(); err != nil {
			t.Errorf("a read in the frame: %v", err)
		}
		// From another thread during the frame: done in the next one.
		during = make([]byte, 4*4*4)
		duringDone = read(during)
	}
	if err := u.Update(); err != nil {
		t.Fatalf("frame 1: %v", err)
	}
	select {
	case <-beforeDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the read before the first frame was not done in the first frame")
	}
	if got := inlineFrameThread.Load(); got != 0 {
		t.Errorf("after frame 1: inlineFrameThread = %d, want 0", got)
	}

	waitForRequests(2)
	select {
	case <-duringDone:
		t.Fatal("a read from another thread during frame 1 returned before frame 2")
	default:
	}
	if err := u.Update(); err != nil {
		t.Fatalf("frame 2: %v", err)
	}
	select {
	case <-duringDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the read from another thread during frame 1 was not done in frame 2")
	}

	for _, buf := range [][]byte{before, during} {
		if buf[0] != 0x5a {
			t.Errorf("a read returned %#x, want the driver's 0x5a", buf[0])
		}
	}
	threads := driver.threads()
	if len(threads) == 0 {
		t.Error("no read reached the driver")
	}
	for _, tid := range threads {
		if tid != frameThread {
			t.Errorf("a read reached the driver on thread %d, want the frame's thread %d", tid, frameThread)
		}
	}

	// A panic in a frame ends the game with an error, the panic's value and
	// stack; every later frame returns it without running.
	game.layout = func() { panic("sailfish test panic") }
	err := u.Update()
	if err == nil || !strings.Contains(err.Error(), "sailfish test panic") || !strings.Contains(err.Error(), "goroutine") {
		t.Fatalf("a frame that panicked: %v, want the panic's value and stack", err)
	}
	if u.isRunning() {
		t.Error("after the panic: running, want not running")
	}
	if got := inlineFrameThread.Load(); got != 0 {
		t.Errorf("after the panic: inlineFrameThread = %d, want 0", got)
	}
	layouts := game.layouts
	for i := range 3 {
		if err2 := u.Update(); !errors.Is(err2, err) {
			t.Errorf("frame %d after the panic: %v, want the panic's error", i+1, err2)
		}
	}
	if game.layouts != layouts {
		t.Errorf("the game was laid out %d times after the panic, want 0", game.layouts-layouts)
	}
}
