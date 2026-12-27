package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// A single-file session has one unpublished payload and a checksum marker
// per finished range. The payload is renamed into place after verification,
// so committing a multi-GB upload doesn't require a second full-size file.
func uploadBodyPath(dir string, meta *uploadSessionMeta) string {
	return filepath.Join(dir, "asset"+assetExtension(meta.Filename))
}

// Read the overflow byte separately: writing even one extra byte to an
// offset writer would corrupt the next part being uploaded concurrently.
func acceptUploadPart(out io.Writer, in io.Reader, want int64, expected string) ([]byte, error) {
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(in, want))
	if err != nil {
		return nil, err
	}
	var extra [1]byte
	if n != want {
		return nil, ErrUploadBadChunk
	}
	if _, err = io.ReadFull(in, extra[:]); err != io.EOF {
		return nil, ErrUploadBadChunk
	}
	digest := h.Sum(nil)
	if expected != "" && !strings.EqualFold(expected, hex.EncodeToString(digest)) {
		return nil, ErrUploadHashMismatch
	}
	return digest, nil
}

// The caller reserves the individual index until its marker is published.
// Distinct ranges never overlap, even if the last one is uploaded first.
func writeUploadRange(dir string, meta *uploadSessionMeta, index int, want int64, in io.Reader, expected string) error {
	marker := chunkPartPath(dir, index)
	dst, err := os.OpenFile(uploadBodyPath(dir, meta), os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		return err
	}
	defer dst.Close()
	out := io.NewOffsetWriter(dst, int64(index)*meta.ChunkSize)
	var digest []byte
	if _, err = os.Stat(marker); err == nil {
		// A reselected file may contain different bytes. Keep the original
		// range valid if its replacement is interrupted or fails verification.
		temp, err := os.CreateTemp(dir, ".replacement-*")
		if err != nil {
			return err
		}
		defer os.Remove(temp.Name())
		defer temp.Close()
		digest, err = acceptUploadPart(temp, in, want, expected)
		if err != nil {
			return err
		}
		if err = os.Remove(marker); err != nil {
			return err
		}
		if _, err = io.CopyN(out, io.NewSectionReader(temp, 0, want), want); err != nil {
			return err
		}
	} else if errors.Is(err, os.ErrNotExist) {
		digest, err = acceptUploadPart(out, in, want, expected)
		if err != nil {
			return err
		}
	} else {
		return err
	}
	if err = dst.Close(); err != nil {
		return err
	}
	return writeAtomicFile(marker, digest)
}

func verifyUploadRanges(dir string, meta *uploadSessionMeta, verified *atomic.Int64, partsSHA string) (string, error) {
	in, err := os.Open(uploadBodyPath(dir, meta))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrUploadBadChunk
	}
	if err != nil {
		return "", err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return "", err
	}
	if info.Size() != meta.Size {
		return "", ErrUploadBadChunk
	}
	// Re-read the staged bytes, not just their markers. The browser has
	// already hashed each slice and sends a digest of those hashes in index
	// order. That also detects mixed writes from two tabs resuming one ID.
	// A legacy caller can still request a whole-file digest instead.
	sum, part := sha256.New(), sha256.New()
	var target io.Writer = part
	if partsSHA == "" {
		target = io.MultiWriter(part, sum)
	}
	buf := make([]byte, 256<<10)
	// Finish the scan on a digest mismatch. One repair pass can then
	// request every damaged range without resending the healthy ones.
	var bad error
	count := uploadNumChunks(meta.Size, meta.ChunkSize)
	for i := 0; i < count; i++ {
		marker := chunkPartPath(dir, i)
		expected, err := os.ReadFile(marker)
		if err != nil || len(expected) != sha256.Size {
			return "", fmt.Errorf("%w %d", ErrUploadBadChunk, i)
		}
		part.Reset()
		want := uploadChunkExpectedSize(meta.Size, meta.ChunkSize, i, count)
		n, err := io.CopyBuffer(target, io.LimitReader(in, want), buf)
		if err != nil {
			return "", err
		}
		if n != want {
			return "", ErrUploadBadChunk
		}
		if !bytes.Equal(expected, part.Sum(nil)) {
			if err := os.Remove(marker); err != nil {
				return "", err
			}
			if bad == nil {
				bad = fmt.Errorf("%w %d", ErrUploadBadChunk, i)
			}
			continue
		}
		if partsSHA != "" {
			sum.Write([]byte(hex.EncodeToString(expected)))
		}
		verified.Add(want)
	}
	if bad != nil {
		return "", bad
	}
	actual := hex.EncodeToString(sum.Sum(nil))
	if partsSHA == "" {
		return actual, nil
	}
	if actual != partsSHA {
		return "", ErrUploadHashMismatch
	}
	return "", nil
}
