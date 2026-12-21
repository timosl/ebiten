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

import "testing"

// hostSim drives the host-driven path (textinput_hostdriver.go) without a
// platform: Start records a seed and opens a session, and the platform's states
// go through admitHostState as in textInputImpl.handleState.
type hostSim struct {
	t      *testing.T
	events textInputEvents
	sender diffSender
	gate   seedGate
	legacy bool
	tick   int64
}

func newHostSim(t *testing.T) *hostSim {
	m := &hostSim{t: t, tick: 10}
	m.events.tick = func() int64 { return m.tick }
	m.sender.events = &m.events
	return m
}

// start is the program starting a session: the seed's generation is returned
// and the host applies it later.
func (m *hostSim) start(before, after string) (*session, int) {
	gen := m.gate.startWithCaret(before+after, len(before))
	ch, end := m.events.start()
	s := &session{ch: ch, end: end, events: &m.events, textBeforeCaret: before, textAfterCaret: after}
	m.events.setActiveSession(s)
	return s, gen
}

// report is the host reporting its buffer: text with the caret at caret (UTF-16
// units, ASCII here), composing or not.
func (m *hostSim) report(text string, caret int, composing bool, gen int) {
	if !admitHostState(&m.gate, &m.sender, &m.events, gen) {
		return
	}
	kind := commitRegular
	if composing {
		kind = commitNone
	}
	handlePlatformState(&m.events, &m.sender, &m.legacy, text, caret, caret, true, kind, false)
}

// update is the program's tick: the session drains its states, and a commit is
// applied to the field, which the next session is seeded with.
func (m *hostSim) update(s *session) (field string, committed bool) {
	m.t.Helper()
	m.tick++
	if err := s.Update(); err != nil {
		m.t.Fatal(err)
	}
	if !s.IsCommitted() {
		return "", false
	}
	c := s.Commit()
	b, a := c.SurroundingText() // panicked before admitHostState kept the caret relation
	return b + c.Text() + a, true
}

// TestHostStaleReseedAfterCommit is a held backspace racing a reseed: the host
// applies the seed of the session that already got the next deletion, and the
// deletion after that is reported against the stale seed. Each backspace must
// delete exactly one character, and nothing may panic.
func TestHostStaleReseedAfterCommit(t *testing.T) {
	m := newHostSim(t)
	sN, gN := m.start("hello", "")
	m.report("hello", 5, false, gN) // the host applied the seed

	m.report("hell", 4, false, gN) // backspace 1
	field, ok := m.update(sN)
	if !ok || field != "hell" {
		t.Fatalf("after backspace 1: %q, %t; want \"hell\", true", field, ok)
	}

	sN1, gN1 := m.start(field, "") // queued to the host's UI thread
	m.report("hel", 3, false, gN)  // backspace 2, before the host applied N+1
	// The host applies the seed of N+1, "hell", which is stale by now.
	m.report("hel", 3, false, gN1) // backspace 3, against the stale seed

	field, ok = m.update(sN1)
	if !ok || field != "hel" {
		t.Fatalf("after backspace 2: %q, %t; want \"hel\", true", field, ok)
	}
	sN2, _ := m.start(field, "")
	field, ok = m.update(sN2)
	if !ok || field != "he" {
		t.Fatalf("after backspace 3: %q, %t; want \"he\", true", field, ok)
	}
}

// TestHostStaleReseedInsertion is the same race with typing: the letter typed
// against the stale seed goes where the caret is, not to an absolute offset of
// the stale text.
func TestHostStaleReseedInsertion(t *testing.T) {
	m := newHostSim(t)
	sN, gN := m.start("ab", "")
	m.report("ab", 2, false, gN)

	m.report("abc", 3, false, gN)
	field, _ := m.update(sN)
	sN1, gN1 := m.start(field, "")  // "abc"
	m.report("abcd", 4, false, gN)  // before the host applied N+1
	m.report("abce", 4, false, gN1) // after it applied the stale "abc"

	field, _ = m.update(sN1)
	sN2, _ := m.start(field, "")
	field, ok := m.update(sN2)
	if !ok || field != "abcde" {
		t.Fatalf("field %q, %t; want \"abcde\", true", field, ok)
	}
}

// TestHostPreeditAfterCommitSurvivesReseed is a letter typed in predictive mode
// right after the input method committed a word: the host keeps its preedit
// through the reseed that follows the commit and reports it under the new
// generation (see GiftView::startTextInput), and the next letter extends the
// word rather than replacing it.
func TestHostPreeditAfterCommitSurvivesReseed(t *testing.T) {
	m := newHostSim(t)
	sN, gN := m.start("", "")
	m.report("", 0, false, gN)
	m.report("hello", 5, true, gN)
	m.report("hello ", 6, false, gN) // the input method commits "hello "
	m.report("hello w", 7, true, gN) // and "w" starts the next word

	field, ok := m.update(sN)
	if !ok || field != "hello " {
		t.Fatalf("field %q, %t; want \"hello \", true", field, ok)
	}
	sN1, gN1 := m.start(field, "")
	if _, ok := m.update(sN1); ok {
		t.Fatal("unexpected commit")
	}
	if got := sN1.Composition().text; got != "w" {
		t.Fatalf("composition %q, want \"w\"", got)
	}

	// The host keeps the preedit and reports its buffer for the new seed.
	m.report("hello w", 7, true, gN1)
	m.report("hello wo", 8, true, gN1) // the next letter
	if _, ok := m.update(sN1); ok {
		t.Fatal("unexpected commit")
	}
	if got := sN1.Composition().text; got != "wo" {
		t.Fatalf("composition %q, want \"wo\"", got)
	}
}

// TestSessionClampsAbsoluteReplacement: a replacement outside the session's
// text never makes Commit.SurroundingText slice out of range.
func TestSessionClampsAbsoluteReplacement(t *testing.T) {
	var events textInputEvents
	events.tick = func() int64 { return 1 }
	ch, end := events.start()
	s := &session{ch: ch, end: end, events: &events, textBeforeCaret: "hel", textAfterCaret: ""}
	events.setActiveSession(s)
	events.send(textInputState{Text: "", ReplacementStartInBytes: 3, ReplacementEndInBytes: 4, CommitKind: commitRegular})
	if err := s.Update(); err != nil {
		t.Fatal(err)
	}
	if !s.IsCommitted() {
		t.Fatal("not committed")
	}
	b, a := s.Commit().SurroundingText()
	if b != "hel" || a != "" {
		t.Errorf("SurroundingText() = %q, %q; want \"hel\", \"\"", b, a)
	}
}
