package c1

import (
	"encoding/binary"
	"hash"
	"hash/fnv"
)

// nodeHasher hashes the nodes of a syntax tree from the inside out. The bytes of a node are
// what the caller appends to buf for it, followed by the hashes of its children, which all
// have the same length. So each node is hashed once, however deep it is nested.
//
// The caller has to append bytes that say what the node is and where each part ends. Then two
// different trees never write the same bytes, short of a collision of the 64-bit hash.
type nodeHasher struct {
	buf    []byte // the bytes of all open nodes, those of the innermost last
	starts []int  // where the bytes of each open node begin in buf
	digest hash.Hash64
}

func newNodeHasher() *nodeHasher {
	return &nodeHasher{digest: fnv.New64a()}
}

// open starts a node, as a child of the one that is open now.
func (h *nodeHasher) open() {
	h.starts = append(h.starts, len(h.buf))
}

// close ends the innermost open node. Its hash takes the place of its bytes.
func (h *nodeHasher) close() uint64 {
	last := len(h.starts) - 1
	start := h.starts[last]
	h.starts = h.starts[:last]
	h.digest.Reset()
	h.digest.Write(h.buf[start:])
	sum := h.digest.Sum64()
	h.buf = binary.BigEndian.AppendUint64(h.buf[:start], sum)
	return sum
}

func appendCount(buf []byte, count int) []byte {
	return binary.AppendUvarint(buf, uint64(count))
}

// appendString puts the length first, so that the end of the string is clear.
func appendString[S string | []byte](buf []byte, s S) []byte {
	return append(appendCount(buf, len(s)), s...)
}

func appendFlags(buf []byte, flags ...bool) []byte {
	for _, flag := range flags {
		if flag {
			buf = append(buf, 1)
		} else {
			buf = append(buf, 0)
		}
	}
	return buf
}
