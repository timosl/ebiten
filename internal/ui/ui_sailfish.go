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

// The sailfish build tag runs the host-driven (mobile) path on Linux: a native
// host owns the window, the OpenGL ES context and the frame loop, and drives
// Ebitengine through mobile/ebitenmobileview, as Android's EbitenView does.
// OpenGL ES is loaded by dlopen (libGLESv2.so*) exactly as on desktop Linux.
// The host reports the display; nothing is asked from a window system.

package ui

import (
	"errors"
	"sync/atomic"
	"syscall"

	"github.com/hajimehoshi/ebiten/v2/internal/color"
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver"
	"github.com/hajimehoshi/ebiten/v2/internal/graphicsdriver/opengl"
)

func init() {
	beforeRender = (*UserInterface).takeOverHostGLState
	// The host's render thread calls Update, holding its context, for every
	// frame it renders: the frame runs on it; see inlineFrames.
	inlineFrames = true
	// It calls them at its vsync, so a frame never waits for the pace of
	// the loop: a frame that is not swapped must not sleep on its thread.
	framesPacedByHost = true
	// Only that thread has the context current. A goroutine that reads
	// pixels elsewhere, during a frame or between frames, has the read done
	// in the next frame, which it asks the host for.
	enterInlineFrame = func() { inlineFrameThread.Store(int64(syscall.Gettid())) }
	leaveInlineFrame = func() { inlineFrameThread.Store(0) }
	offFrameThread = func(u *UserInterface) bool {
		t := inlineFrameThread.Load()
		return t == 0 || t != int64(syscall.Gettid())
	}
	// The read is queued first and the frame asked for after, so the frame
	// cannot pass before the read is there for it.
	requestFrameFor = (*UserInterface).ScheduleFrame
	// The host draws the frame's framebuffer as a texture in its scene, over
	// the wallpaper (Qt Quick on Sailfish OS, premultiplied alpha): a
	// transparent screen lets the wallpaper show where the game paints
	// nothing.
	screenTransparentAvailable = true
}

// inlineFrameThread is the thread id of the frame in progress, 0 between
// frames.
var inlineFrameThread atomic.Int64

type graphicsDriverCreatorImpl struct {
	colorSpace color.ColorSpace
}

func (g *graphicsDriverCreatorImpl) newAuto() (graphicsdriver.Graphics, GraphicsLibrary, error) {
	graphics, err := g.newOpenGL()
	return graphics, GraphicsLibraryOpenGL, err
}

func (g *graphicsDriverCreatorImpl) newOpenGL() (graphicsdriver.Graphics, error) {
	return opengl.NewGraphics()
}

func (*graphicsDriverCreatorImpl) newDirectX() (graphicsdriver.Graphics, error) {
	return nil, errors.New("ui: DirectX is not supported in this environment")
}

func (*graphicsDriverCreatorImpl) newMetal() (graphicsdriver.Graphics, error) {
	return nil, errors.New("ui: Metal is not supported in this environment")
}

func (*graphicsDriverCreatorImpl) newPlayStation5() (graphicsdriver.Graphics, error) {
	return nil, errors.New("ui: PlayStation 5 is not supported in this environment")
}

// As on Android, the outside size is in device-independent pixels and the
// surface in native pixels.

func dipToNativePixels(x float64, scale float64) float64 {
	return x * scale
}

func dipFromNativePixels(x float64, scale float64) float64 {
	return x / scale
}

// SetDisplayInfo records the size of the display in native pixels and its
// device scale factor, as the host reports them.
//
// SetDisplayInfo is concurrent safe.
func (u *UserInterface) SetDisplayInfo(width, height int, scale float64) {
	if scale <= 0 {
		scale = 1
	}
	theDisplayInfo.Store(&displayInfoValues{
		width:  float64(width),
		height: float64(height),
		scale:  scale,
	})
}

// refreshDisplayInfo does nothing: the host pushes the display info through
// SetDisplayInfo.
func (u *UserInterface) refreshDisplayInfo() {
}

// takeOverHostGLState runs on the rendering thread before every frame. The
// host shares its context with Ebitengine and may have bound another
// framebuffer (Qt Quick's FBO, which can be recreated on a resize) and changed
// the bindings Ebitengine caches. Taking over re-reads GL_FRAMEBUFFER_BINDING
// as the screen framebuffer and forgets the cached bindings, but keeps
// Ebitengine's objects; see opengl.Graphics.TakeOverHostState.
func (u *UserInterface) takeOverHostGLState() error {
	select {
	case <-u.graphicsLibraryInitCh:
	default:
		// The driver is not created yet; its initialization reads the state.
		return nil
	}
	if t, ok := u.graphicsDriver.(interface{ TakeOverHostState() error }); ok {
		return t.TakeOverHostState()
	}
	if r, ok := u.graphicsDriver.(interface{ Reset() error }); ok {
		return r.Reset()
	}
	return nil
}

func (u *UserInterface) RunOnMainThread(f func()) {
	panic("ui: RunOnMainThread is not supported for this platform")
}
