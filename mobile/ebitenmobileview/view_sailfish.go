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

package ebitenmobileview

import (
	"github.com/hajimehoshi/ebiten/v2/internal/ui"
)

// exitOnTermination reports whether Update ends the process on
// ebiten.Termination. The host gets the error back; see Update.
const exitOnTermination = false

// SetDisplayInfo reports the size of the display in native pixels and its
// device scale factor. The host calls it before the first Layout and whenever
// the display changes.
//
// SetDisplayInfo is concurrent safe.
func SetDisplayInfo(width, height int, scale float64) {
	ui.Get().SetDisplayInfo(width, height, scale)
}

// SetSurfaceSize reports the size of the framebuffer Update renders into, in
// pixels. Without it, the size is derived from the view's size in
// device-independent pixels and the device scale factor.
//
// SetSurfaceSize is concurrent safe.
func SetSurfaceSize(width, height int) {
	ui.Get().SetSurfaceSize(width, height)
}
