package main

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
)

// The socket receives one private, fully filtered View before any patches.
// A base belongs to a single connection, never to a player, HTTP response or
// other browser tab. Encode outside the world lock from immutable JSON bytes.
type streamBase struct {
	boot         string
	rev          int64
	view, player fields
}
type fields map[string]json.RawMessage

type updateFrame struct {
	Base int64
	Boot string
	Rev  int64
	Set  fields    `json:",omitempty"`
	Me   fields    `json:",omitempty"`
	Fog  []fogSpan `json:",omitempty"`
}
type fogSpan struct {
	At   int
	Text string
}

// Seen is base64 ASCII. A step changes short runs in a few map rows. Send
// replacements at encoded offsets so the browser never re-encodes the map.
// If the lengths change send the complete field through the normal patch.
func fogChanges(old, next []byte) []fogSpan {
	if len(old) != len(next) || len(next) < 32 || old[0] != '"' || next[0] != '"' {
		return nil
	}
	old, next = old[1:len(old)-1], next[1:len(next)-1]
	var spans []fogSpan
	start, end := -1, 0
	for i, b := range next {
		if old[i] == b {
			continue
		}
		if start >= 0 && i-end > 22 {
			spans = append(spans, fogSpan{start, string(next[start:end])})
			start = -1
		}
		if start < 0 {
			start = i
		}
		end = i + 1
	}
	if start >= 0 {
		spans = append(spans, fogSpan{start, string(next[start:end])})
	}
	return spans
}
func changes(old, current fields) (fields, bool) {
	// A future omitted property cannot be represented as a null replacement.
	// Fall back to a fresh snapshot on any shape change.
	if len(old) != len(current) {
		return nil, false
	}
	diff := fields{}
	for key, v := range current {
		before, ok := old[key]
		if !ok {
			return nil, false
		}
		if !bytes.Equal(before, v) {
			diff[key] = v
		}
	}
	return diff, true
}

// Parse the two levels we compare in a single pass. The decoder's result
// expires at the next read, so store ranges in our own immutable input.
// Only the server's marshaled structs enter this function.
func (next *streamBase) index(full []byte) error {
	dec := jsontext.NewDecoder(bytes.NewBuffer(full), jsontext.AllowDuplicateNames(true))
	next.view = make(fields, 40)
	next.player = make(fields, 64)
	dst := next.view
	if token, err := dec.ReadToken(); err != nil || token.Kind() != '{' {
		return errors.New("invalid private view")
	}
	for dec.StackDepth() > 0 {
		name, err := dec.ReadToken()
		if err != nil {
			return err
		}
		if name.Kind() == '}' {
			dst = next.view
			continue
		}
		key := name.String()
		if dec.StackDepth() == 1 {
			switch key {
			case "Boot", "Rev":
				if err := dec.SkipValue(); err != nil {
					return err
				}
				continue
			case "Me":
				if token, err := dec.ReadToken(); err != nil || token.Kind() != '{' {
					return errors.New("invalid seat view")
				}
				dst = next.player
				continue
			}
		}
		value, err := dec.ReadValue()
		if err != nil {
			return err
		}
		end := int(dec.InputOffset())
		dst[key] = full[end-len(value) : end : end]
	}
	if next.player["ID"] == nil {
		return errors.New("missing seat in private view")
	}
	return nil
}

func (base *streamBase) encode(boot string, rev int64, full []byte) ([]byte, error) {
	next := streamBase{boot: boot, rev: rev}
	if err := next.index(full); err != nil {
		return nil, err
	}
	prev := *base
	*base = next
	if prev.rev == 0 || prev.rev >= rev || prev.boot != boot || !bytes.Equal(prev.player["ID"], next.player["ID"]) {
		return full, nil
	}
	world, ok := changes(prev.view, next.view)
	self, okMe := changes(prev.player, next.player)
	if !ok || !okMe {
		return full, nil
	}
	frame := updateFrame{Base: prev.rev, Boot: boot, Rev: rev, Set: world, Me: self}
	if seen, changed := self["Seen"]; changed {
		if spans := fogChanges(prev.player["Seen"], seen); len(spans) > 0 {
			delete(self, "Seen")
			frame.Fog = spans
		}
	}
	data, err := json.Marshal(frame)
	if err != nil {
		return nil, err
	}
	if len(data) >= len(full) {
		return full, nil
	}
	return data, nil
}
