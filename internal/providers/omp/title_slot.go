package omp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

const titleSlotBytes = 256

type titleSlot struct {
	Type      string `json:"type"`
	V         int    `json:"v"`
	Title     string `json:"title"`
	Source    string `json:"source,omitempty"`
	UpdatedAt string `json:"updatedAt"`
	Pad       string `json:"pad"`
}

// serializeTitleSlot builds OMP's fixed-width 256-byte Line 1 title header,
// binary-search truncating title on rune boundaries so the trailing newline
// lands at byte offset 255.
func serializeTitleSlot(title, source, updatedAt string) ([]byte, error) {
	if updatedAt == "" {
		updatedAt = nowISO()
	}
	slot := titleSlot{
		Type:      "title",
		V:         1,
		Title:     title,
		Source:    source,
		UpdatedAt: updatedAt,
		Pad:       "",
	}
	unpadded, err := encodeJSONLine(slot)
	if err != nil {
		return nil, err
	}
	if len(unpadded) > titleSlotBytes {
		runes := []rune(title)
		lo, hi, best := 0, len(runes), -1
		for lo <= hi {
			mid := (lo + hi) / 2
			slot.Title = string(runes[:mid])
			candidate, encErr := encodeJSONLine(slot)
			if encErr != nil {
				return nil, encErr
			}
			if len(candidate) <= titleSlotBytes {
				best = mid
				lo = mid + 1
			} else {
				hi = mid - 1
			}
		}
		if best < 0 {
			return nil, fmt.Errorf("omp: title slot metadata exceeds %d bytes", titleSlotBytes)
		}
		slot.Title = string(runes[:best])
		unpadded, err = encodeJSONLine(slot)
		if err != nil {
			return nil, err
		}
	}
	padLen := titleSlotBytes - len(unpadded)
	if padLen < 0 {
		return nil, fmt.Errorf("omp: unpadded title slot %d exceeds %d bytes", len(unpadded), titleSlotBytes)
	}
	slot.Pad = strings.Repeat(" ", padLen)
	out, err := encodeJSONLine(slot)
	if err != nil {
		return nil, err
	}
	if len(out) != titleSlotBytes || out[titleSlotBytes-1] != '\n' {
		return nil, fmt.Errorf("omp: serialized title slot is %d bytes, want %d", len(out), titleSlotBytes)
	}
	return out, nil
}

func encodeJSONLine(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
