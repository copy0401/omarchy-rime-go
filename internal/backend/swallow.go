package backend

// swallowedKeys tracks presses that were consumed by Rime and therefore were
// not forwarded to the client.  Their matching releases must be swallowed as
// well, otherwise the client sees releases without presses.
//
// More than one key can be held at a time (for example while typing with
// Backspace held down), so a single remembered key is not sufficient.  The
// caller serializes access with the backend's mutex.
//
// Both backends track keys by hardware keycode.  The X11 backend must not
// use the keysym: it depends on the modifiers held at the time of the
// event, so the release of a shifted key can arrive as a different keysym
// and the entry would never match.
type swallowedKeys struct {
	keys map[uint32]struct{}
}

func (s *swallowedKeys) remember(key uint32) {
	if s.keys == nil {
		s.keys = make(map[uint32]struct{})
	}
	s.keys[key] = struct{}{}
}

// consumeRelease reports whether key was swallowed and forgets it.  A release
// is consumed at most once; an auto-repeated press does not leave extra
// entries behind.
func (s *swallowedKeys) consumeRelease(key uint32) bool {
	if _, ok := s.keys[key]; !ok {
		return false
	}
	delete(s.keys, key)
	return true
}

// forget stops treating the release as swallowed.  A key that was consumed
// at first can later be forwarded during the same hold (for example the
// synthetic repeat of Backspace after the composition emptied, or another
// press of the same key).  The client then has the key down and must receive
// its release, otherwise it keeps repeating the key forever.
func (s *swallowedKeys) forget(key uint32) {
	delete(s.keys, key)
}

// reset forgets all keys when the input method loses focus.  Releases that
// happen after a focus change belong to the new client and must not be
// matched with presses from the old one.
func (s *swallowedKeys) reset() {
	s.keys = nil
}
