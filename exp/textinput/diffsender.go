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

// diffSender turns snapshots of a platform text buffer, seeded with the active
// session's surrounding text, into textInputState updates, by diffing each
// snapshot against a baseline: the last seed, or the buffer the last commit
// left behind.
//
// A commit ends the session, while the platform keeps reporting edits until the
// application starts the next one. A platform can also apply the seed of a
// session after that session got its commit. An edit can therefore reach a
// session whose surrounding text is not the baseline. It is expressed relative
// to the caret, as applying a commit leaves the application's caret at the end
// of the committed text, where the buffer's is, and in runes, as the text
// around the caret can have other lengths in bytes.
type diffSender struct {
	events *textInputEvents

	// lastSentValue/lastSentCommitted/lastSentSelStart/lastSentSelEnd: the last
	// state sent, used to drop trailing duplicate events (e.g. the input after
	// compositionend). The selection is the one reported within the preedit,
	// which can move while the buffer stays the same.
	lastSentValue     string
	lastSentCommitted bool
	lastSentSelStart  int
	lastSentSelEnd    int

	// baselineValue is the text the buffer's snapshots are diffed against and
	// baselineCaretInBytes the caret within it: the last seed until a commit, and
	// the buffer that commit left behind afterwards.
	//
	// A composition leaves them alone: its finalization must commit the whole
	// composition, not the difference from its last snapshot.
	baselineValue        string
	baselineCaretInBytes int
}

// reset records that the platform buffer was reseeded with value and the caret
// at caretInBytes, making it the diff baseline.
func (d *diffSender) reset(value string, caretInBytes int) {
	d.lastSentValue = value
	d.lastSentCommitted = true
	d.lastSentSelStart = 0
	d.lastSentSelEnd = 0
	d.baselineValue = value
	d.baselineCaretInBytes = caretInBytes
}

// compositionSelectionInBytes returns the selection within the preedit, as a
// byte range relative to the preedit's start. The preedit occupies preeditLen
// bytes of value from preeditStart, and selStartInUTF16 and selEndInUTF16 are
// the buffer's selection.
//
// caretAtPreeditEnd pins the selection to the preedit's end, for platforms
// whose reported selection does not track the preedit (a virtual keyboard, or
// iOS reporting the selection from before the preedit was inserted).
func compositionSelectionInBytes(value string, preeditStart, preeditLen, selStartInUTF16, selEndInUTF16 int, caretAtPreeditEnd bool) (start, end int) {
	if caretAtPreeditEnd {
		return preeditLen, preeditLen
	}
	startInBytes := convertUTF16CountToByteCount(value, selStartInUTF16)
	endInBytes := convertUTF16CountToByteCount(value, selEndInUTF16)
	return min(max(startInBytes-preeditStart, 0), preeditLen), min(max(endInBytes-preeditStart, 0), preeditLen)
}

// handlePlatformState reports a platform text-buffer state: diffed by sender
// for the active session, or delivered whole to the deprecated focused Field.
// fieldFocused reports whether a Field is focused, evaluated by the caller
// outside its own locks. handlePlatformState reports whether the caller must
// clear the platform text buffer.
//
// A state with neither an active session nor a focused Field is dropped: it is
// either the echo of a seeding whose session is not yet registered
// (startSession installs the session only after starting the platform text
// input), or the teardown noise of a dismissal.
func handlePlatformState(events *textInputEvents, sender *diffSender, legacyCleared *bool, value string, selStartInUTF16, selEndInUTF16 int, caretAtPreeditEnd bool, kind commitKind, fieldFocused bool) (clearBuffer bool) {
	if events.getActiveSession() != nil {
		sender.trySend(value, selStartInUTF16, selEndInUTF16, caretAtPreeditEnd, kind)
		return false
	}

	// The legacy whole-value path serves only the deprecated Field.
	// TODO: Remove this path once Field is gone; a Composer session is always
	// active otherwise.
	if !fieldFocused {
		return false
	}
	if !events.isOpen() {
		return false
	}
	if *legacyCleared {
		*legacyCleared = false
		if value == "" {
			return false
		}
	}
	events.send(textInputState{
		Text:                             value,
		CompositionSelectionStartInBytes: convertUTF16CountToByteCount(value, selStartInUTF16),
		CompositionSelectionEndInBytes:   convertUTF16CountToByteCount(value, selEndInUTF16),
		ReplacementStartInBytes:          noReplacement,
		ReplacementEndInBytes:            noReplacement,
		CommitKind:                       kind,
	})
	if kind.committed() {
		events.end()
		*legacyCleared = true
		return true
	}
	return false
}

// trySend diffs the buffer against the baseline and sends the edit as a
// replacement range. value is the buffer's current content and selStartInUTF16
// and selEndInUTF16 its selection; caretAtPreeditEnd is documented at
// [compositionSelectionInBytes].
func (d *diffSender) trySend(value string, selStartInUTF16, selEndInUTF16 int, caretAtPreeditEnd bool, kind commitKind) {
	// A composition is compared against the last state sent in
	// trySendComposition, which knows the selection it would report.
	if kind.committed() && d.lastSentCommitted && value == d.lastSentValue {
		return
	}

	if !kind.committed() {
		if d.trySendComposition(value, selStartInUTF16, selEndInUTF16, caretAtPreeditEnd) {
			return
		}
		// A virtual-keyboard deletion removes committed bytes; deliver it as a
		// commit whose key does not pass through to the game.
		kind = commitRegular
	}

	// The caret is at the end of the committed text; anchor on it so an
	// insertion into repeated surrounding text is not misplaced at the end.
	caretInBytes := convertUTF16CountToByteCount(value, selStartInUTF16)
	text, replStartInBytes, replEndInBytes := computeReplacement(d.baselineValue, value, caretInBytes)

	// Applying the commit leaves the application's caret at the end of the
	// committed text: the baseline for the edits reported until the buffer is
	// reseeded.
	committedCaretInBytes := replStartInBytes + len(text)

	d.events.send(textInputState{
		Text:                       text,
		ReplacementRelativeToCaret: true,
		ReplacementStartInRunes:    runeCountBetween(d.baselineValue, d.baselineCaretInBytes, replStartInBytes),
		ReplacementEndInRunes:      runeCountBetween(d.baselineValue, d.baselineCaretInBytes, replEndInBytes),
		CommitKind:                 kind,
	})
	d.lastSentValue = value
	d.lastSentCommitted = true
	d.baselineValue = value
	d.baselineCaretInBytes = committedCaretInBytes
	d.events.end()
}

// trySendComposition sends the buffer as a preedit inserted at the baseline's
// caret, and reports whether it could: a preedit cannot express an edit that
// removes text from the baseline. The arguments are documented at
// [diffSender.trySend].
func (d *diffSender) trySendComposition(value string, selStartInUTF16, selEndInUTF16 int, caretAtPreeditEnd bool) bool {
	// The preedit ends where the unchanged after-caret text begins. Anchor there
	// rather than at the caret, which may sit inside the preedit during
	// conversion, so the preedit is located correctly even when the surrounding
	// text repeats.
	preeditEnd := len(value) - (len(d.baselineValue) - d.baselineCaretInBytes)
	text, replStartInBytes, replEndInBytes := computeReplacement(d.baselineValue, value, preeditEnd)
	if replStartInBytes < replEndInBytes {
		return false
	}
	if text == "" && d.lastSentCommitted {
		// Nothing is composed, and no preedit was reported that needs clearing.
		return true
	}

	// The selection is relative to the preedit's start.
	selStartInBytes, selEndInBytes := compositionSelectionInBytes(value, replStartInBytes, len(text), selStartInUTF16, selEndInUTF16, caretAtPreeditEnd)
	if value == d.lastSentValue && !d.lastSentCommitted &&
		selStartInBytes == d.lastSentSelStart && selEndInBytes == d.lastSentSelEnd {
		// Neither the preedit nor the selection within it moved.
		return true
	}

	d.events.send(textInputState{
		Text:                             text,
		CompositionSelectionStartInBytes: selStartInBytes,
		CompositionSelectionEndInBytes:   selEndInBytes,
		ReplacementStartInBytes:          noReplacement,
		ReplacementEndInBytes:            noReplacement,
		CommitKind:                       commitNone,
	})
	d.lastSentValue = value
	d.lastSentCommitted = false
	d.lastSentSelStart = selStartInBytes
	d.lastSentSelEnd = selEndInBytes
	return true
}
