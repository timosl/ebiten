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

// Modified in github.com/timosl/ebiten, for Sailfish OS.

package textinput

import (
	"slices"
)

// seedGate arbitrates asynchronous reseeding of a platform text buffer. Start
// posts a seed the platform applies later, and every state the platform
// reports carries the generation of the seed its buffer was on. Until the new
// seed is applied, the buffer still holds the previous target, so states of
// the previous generation are genuine edits and stay accepted; states of an
// abandoned target are dropped.
type seedGate struct {
	generation int
	abandoned  int

	// seeds holds the seeds that no state was admitted for yet, in order of
	// generation, as the platform can apply a seed after a newer one was posted.
	// A seed is also dropped when a state of a newer one is admitted, and by
	// abandon.
	seeds []seed
}

// seed is the content a platform text buffer is seeded with.
type seed struct {
	generation   int
	value        string
	caretInBytes int
}

// start records value, with the caret at caretInBytes, as the next seed and
// returns its generation.
func (g *seedGate) start(value string, caretInBytes int) int {
	g.generation++
	g.seeds = append(g.seeds, seed{
		generation:   g.generation,
		value:        value,
		caretInBytes: caretInBytes,
	})
	return g.generation
}

// abandon marks the current generation's target abandoned, dropping its
// states from now on.
func (g *seedGate) abandon() {
	g.abandoned = g.generation
	g.seeds = nil
}

// admit reports whether a state of generation is delivered. For the first state
// of a generation, admit also returns the seed the platform has applied, which
// the caller must make the diff baseline.
func (g *seedGate) admit(generation int) (applied *seed, ok bool) {
	if generation <= g.abandoned || generation > g.generation {
		return nil, false
	}
	i := slices.IndexFunc(g.seeds, func(s seed) bool {
		return s.generation == generation
	})
	if i < 0 {
		return nil, true
	}
	s := g.seeds[i]
	g.seeds = slices.Delete(g.seeds, 0, i+1)
	return &s, true
}
