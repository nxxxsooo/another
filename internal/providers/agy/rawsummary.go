package agy

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// Antigravity's Agent View reads the title from raw_summary, a protobuf
// message kept beside the title column: field 1 is the displayed title, and
// field 15 is a message whose field 1 is the annotation title. Only those two
// are rewritten, over the wire format, so every other field survives byte for
// byte without another knowing what it means.
const (
	rawTitleField       = 1
	rawAnnotationsField = 15
	annotationNameField = 1

	retitleAttempts = 5
)

var errBadWire = errors.New("agy: not a protobuf message")

type wireField struct {
	number  uint64
	kind    uint64
	raw     []byte // the whole field, tag included
	payload []byte // contents of a length-delimited field
}

const (
	wireStartGroup = 3
	wireEndGroup   = 4
	maxGroupDepth  = 100
)

// nextField reads the field at the start of b. A group is one field, from its
// start tag through the matching end tag. An end tag is returned on its own for
// the group that is being read.
func nextField(b []byte, depth int) (wireField, error) {
	tag, n := binary.Uvarint(b)
	if n <= 0 || tag>>3 == 0 {
		return wireField{}, errBadWire
	}
	f := wireField{number: tag >> 3, kind: tag & 7}
	size := 0
	switch f.kind {
	case 0:
		_, size = binary.Uvarint(b[n:])
		if size <= 0 {
			return f, errBadWire
		}
	case 1:
		size = 8
	case 2:
		length, m := binary.Uvarint(b[n:])
		if m <= 0 || length > uint64(len(b)-n-m) {
			return f, errBadWire
		}
		size = m + int(length)
		f.payload = b[n+m : n+size]
	case wireStartGroup:
		if depth >= maxGroupDepth {
			return f, errBadWire
		}
		for {
			inner, err := nextField(b[n+size:], depth+1)
			if err != nil {
				return f, err
			}
			size += len(inner.raw)
			if inner.kind == wireEndGroup {
				if inner.number != f.number {
					return f, errBadWire
				}
				break
			}
		}
	case wireEndGroup:
	case 5:
		size = 4
	default:
		return f, errBadWire
	}
	if size > len(b)-n {
		return f, errBadWire
	}
	f.raw = b[:n+size]
	return f, nil
}

func splitWire(b []byte) ([]wireField, error) {
	var out []wireField
	for len(b) > 0 {
		f, err := nextField(b, 0)
		if err != nil {
			return nil, err
		}
		if f.kind == wireEndGroup {
			return nil, errBadWire
		}
		out = append(out, f)
		b = b[len(f.raw):]
	}
	return out, nil
}

func bytesField(number uint64, value []byte) []byte {
	out := binary.AppendUvarint(nil, number<<3|2)
	out = binary.AppendUvarint(out, uint64(len(value)))
	return append(out, value...)
}

// setStringField replaces every occurrence of a string field where it stands,
// and puts it first when the message has none: protobuf omits an empty string.
func setStringField(fields []wireField, number uint64, value string) ([]byte, error) {
	var out []byte
	found := false
	for _, f := range fields {
		if f.number != number {
			out = append(out, f.raw...)
			continue
		}
		if f.kind != 2 {
			return nil, errBadWire
		}
		out = append(out, bytesField(number, []byte(value))...)
		found = true
	}
	if !found {
		out = append(bytesField(number, []byte(value)), out...)
	}
	return out, nil
}

func retitleSummaryBlob(blob []byte, title string) ([]byte, error) {
	fields, err := splitWire(blob)
	if err != nil {
		return nil, err
	}
	for i, f := range fields {
		if f.number != rawAnnotationsField {
			continue
		}
		if f.kind != 2 {
			return nil, errBadWire
		}
		inner, err := splitWire(f.payload)
		if err != nil {
			return nil, err
		}
		payload, err := setStringField(inner, annotationNameField, title)
		if err != nil {
			return nil, err
		}
		fields[i].raw = bytesField(rawAnnotationsField, payload)
	}
	return setStringField(fields, rawTitleField, title)
}

// retitleRawSummary swaps the blob only while it is still the one that was
// read, because a running agy rewrites it. A blob another cannot parse is left
// as it is and reported.
func retitleRawSummary(ctx context.Context, db *sql.DB, id, title string) error {
	for attempt := 0; attempt < retitleAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt) * 50 * time.Millisecond):
			}
		}
		var old []byte
		err := db.QueryRowContext(ctx, `SELECT raw_summary FROM conversation_summaries WHERE conversation_id = ?`, id).Scan(&old)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(old) == 0 {
			return nil
		}
		updated, err := retitleSummaryBlob(old, title)
		if err != nil {
			return fmt.Errorf("title not updated in Agent View: %w", err)
		}
		res, err := db.ExecContext(ctx, `UPDATE conversation_summaries SET raw_summary = ? WHERE conversation_id = ? AND raw_summary = ?`, updated, id, old)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n > 0 {
			return err
		}
	}
	return errors.New("agy kept rewriting the summary")
}
