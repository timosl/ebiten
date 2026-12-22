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

//go:build sailfish

package ebitenmobileview

import (
	"github.com/hajimehoshi/ebiten/v2/internal/ui"
)

// The platform calls Update with its OpenGL context current. At the first frame,
// the framebuffer for the game must be bound, and it must keep its name as long
// as the context exists. If the platform uses the context itself, it must
// restore the state the last Update left before it calls Update again, including
// the framebuffer binding and the vertex array with its contents. State that
// Ebitengine does not set, such as the depth test, must be at its default.

// SetDisplayInfo sets the size of the display, in pixels, and its device scale
// factor. Until SetDisplayInfo is called, the device scale factor is 1.
//
// SetDisplayInfo is concurrent safe.
func SetDisplayInfo(width, height int, scale float64) {
	ui.Get().SetDisplayInfo(width, height, scale)
}

// OnSurfaceChanged reports the size of the rendering surface in pixels. Without
// it, the size is derived from the view's size in device-independent pixels.
//
// OnSurfaceChanged is concurrent safe.
func OnSurfaceChanged(width, height int) {
	ui.Get().SetSurfaceSize(width, height)
}
