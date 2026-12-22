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
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/internal/ui"
)

// UpdateTouchOnSailfish reports a touch that began or moved. x and y are its
// position in device-independent pixels, relative to the view.
func UpdateTouchOnSailfish(id int, x, y float64) {
	inputMu.Lock()
	defer inputMu.Unlock()
	touches[ui.TouchID(id)] = position{x, y}
	updateInput(nil)
}

// EndTouchOnSailfish reports a touch that ended or was cancelled.
func EndTouchOnSailfish(id int) {
	inputMu.Lock()
	defer inputMu.Unlock()
	delete(touches, ui.TouchID(id))
	updateInput(nil)
}

// OnKeyDownOnSailfish reports a key press and the characters it produces. key is
// negative if Ebitengine has no key for the pressed one.
func OnKeyDownOnSailfish(key ebiten.Key, keyString string) {
	inputMu.Lock()
	defer inputMu.Unlock()
	if key >= 0 {
		keyPressedTimes[key] = ui.Get().InputTime()
	}
	var runes []rune
	for _, r := range keyString {
		if !unicode.IsPrint(r) {
			continue
		}
		runes = append(runes, r)
	}
	updateInput(runes)
}

// OnKeyUpOnSailfish reports a key release. key is negative if Ebitengine has no
// key for the released one.
func OnKeyUpOnSailfish(key ebiten.Key) {
	inputMu.Lock()
	defer inputMu.Unlock()
	if key >= 0 {
		setKeyReleased(ui.Key(key))
	}
	updateInput(nil)
}
