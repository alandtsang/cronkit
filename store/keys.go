package store

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"time"
)

func writePart(h hash.Hash, s string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(s)))
	h.Write(size[:])
	h.Write([]byte(s))
}

// ScheduledDedupKey uses the nominal scheduled instant, never callback time.
// UTC microsecond precision matches the planned MySQL timestamp representation.
// Sub-microsecond inputs are rejected rather than silently conflated.
func ScheduledDedupKey(job JobKey, at time.Time) (string, error) {
	if job.Namespace == "" || job.Name == "" || at.IsZero() || at.Nanosecond()%1000 != 0 {
		return "", ErrInvalid
	}
	h := sha256.New()
	writePart(h, job.Namespace)
	writePart(h, job.Name)
	writePart(h, at.UTC().Format(time.RFC3339Nano))
	return "s:" + hex.EncodeToString(h.Sum(nil)), nil
}

// ManualDedupKey scopes an opaque caller request ID to a job. Callers must
// generate a fresh request ID for each distinct non-idempotent request.
func ManualDedupKey(job JobKey, requestID string) (string, error) {
	if job.Namespace == "" || job.Name == "" || requestID == "" {
		return "", ErrInvalid
	}
	h := sha256.New()
	writePart(h, job.Namespace)
	writePart(h, job.Name)
	writePart(h, requestID)
	return "m:" + hex.EncodeToString(h.Sum(nil)), nil
}
