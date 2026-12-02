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

// Touch phases of UpdateTouchOnSailfish.
const (
	TouchPhaseBegan     = 0
	TouchPhaseMoved     = 1
	TouchPhaseEnded     = 2
	TouchPhaseCancelled = 3
)

// UpdateTouchOnSailfish reports a touch point of the host view. x and y are in
// device-independent pixels, relative to the view's top-left corner.
func UpdateTouchOnSailfish(id int, phase int, x, y float64) {
	inputMu.Lock()
	defer inputMu.Unlock()
	switch phase {
	case TouchPhaseBegan, TouchPhaseMoved:
		touches[ui.TouchID(id)] = position{x, y}
		updateInput(nil)
	case TouchPhaseEnded, TouchPhaseCancelled:
		delete(touches, ui.TouchID(id))
		updateInput(nil)
	}
}

// Keys of UpdateKeyOnSailfish. The numbers are the GIFT_KEY_* values of gift's
// host ABI (sailfish/shim/gift_host.h).
const (
	KeyEnter     = 1
	KeyBackspace = 2
	KeyDelete    = 3
	KeyTab       = 4
	KeyEscape    = 5
	KeyLeft      = 6
	KeyRight     = 7
	KeyUp        = 8
	KeyDown      = 9
	KeyHome      = 10
	KeyEnd       = 11
	KeyPageUp    = 12
	KeyPageDown  = 13
	KeySpace     = 14
)

var sailfishKeyToUIKey = map[int]ui.Key{
	KeyEnter:     ui.KeyEnter,
	KeyBackspace: ui.KeyBackspace,
	KeyDelete:    ui.KeyDelete,
	KeyTab:       ui.KeyTab,
	KeyEscape:    ui.KeyEscape,
	KeyLeft:      ui.KeyArrowLeft,
	KeyRight:     ui.KeyArrowRight,
	KeyUp:        ui.KeyArrowUp,
	KeyDown:      ui.KeyArrowDown,
	KeyHome:      ui.KeyHome,
	KeyEnd:       ui.KeyEnd,
	KeyPageUp:    ui.KeyPageUp,
	KeyPageDown:  ui.KeyPageDown,
	KeySpace:     ui.KeySpace,
}

// UpdateKeyOnSailfish reports a key of the host going down (pressed) or up,
// as Android reports KEYCODE_ENTER and the like: the return key of the
// platform keyboard is a key, not text. Unknown keys are ignored.
func UpdateKeyOnSailfish(key int, pressed bool) {
	k, ok := sailfishKeyToUIKey[key]
	if !ok {
		return
	}
	inputMu.Lock()
	defer inputMu.Unlock()
	if pressed {
		keyPressedTimes[k] = ui.Get().InputTime()
	} else {
		setKeyReleased(k)
	}
	updateInput(nil)
}

// AppendRunesOnSailfish reports characters typed outside a text input session,
// e.g. on a hardware keyboard.
func AppendRunesOnSailfish(runes []rune) {
	inputMu.Lock()
	defer inputMu.Unlock()
	updateInput(runes)
}
