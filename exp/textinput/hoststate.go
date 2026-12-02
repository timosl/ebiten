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

package textinput

// admitHostState admits a state a host-driven platform text buffer reported
// for generation (see seedGate), and switches sender's diff baseline when the
// state is the first one reported for the latest seed. It reports whether the
// state is to be delivered.
//
// The seed is applied asynchronously, so by the time the platform applies it,
// states of the previous generation may already have been diffed into a commit
// for the session the seed is for. The seed then holds the field as it was
// before that commit, and the edits reported against it belong to the session
// after the commit: the baseline switches to the seed, but the edits stay
// relative to the caret (see diffSender.resetCommitted). Diffing them as the
// seeded session's own edits would hand the next session absolute offsets into
// a text it does not have.
func admitHostState(gate *seedGate, sender *diffSender, events *textInputEvents, generation int) bool {
	resetBaseline, ok := gate.admit(generation)
	if !ok {
		return false
	}
	if !resetBaseline {
		return true
	}
	if events.sessionHasCommit() {
		sender.resetCommitted(gate.pendingValue, gate.pendingCaretInBytes)
	} else {
		sender.reset(gate.pendingValue)
	}
	return true
}
