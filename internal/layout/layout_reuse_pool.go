package layout

import (
	"slices"
	"sync"
)

// reuseStorage is the backing of the lists one layout records. A page that
// changes on every frame needs them on every frame, at about the same size.
type reuseStorage struct {
	nodes     []reuseNode
	recs      []boxReuse
	cells     []cellReuse
	deferred  []uint64
	match     []int32
	class     []reuseClass
	cellNodes []int32
}

// maxPooledReuseNodes keeps the lists of one huge page from staying around.
const maxPooledReuseNodes = 1 << 16

var reuseStoragePool sync.Pool //nolint:gochecknoglobals // free list shared by every layout, like the chunk pools.

// newReuseState takes its lists from a released layout when there is one. Every
// list is empty, and its backing holds no pointers.
func newReuseState(opts reuseOptions) *reuseState {
	state := &reuseState{opts: opts, at: -1}

	if held, ok := reuseStoragePool.Get().(*reuseStorage); ok {
		state.storage = held
		state.nodes, state.recs, state.cells = held.nodes, held.recs, held.cells
		state.deferred, state.match, state.class = held.deferred, held.match, held.class
		state.cellNodes = held.cellNodes
	}

	return state
}

// recycle gives the lists back once nothing can read them: the result they
// belong to was released, and a layout that reuses it has finished.
func (s *reuseState) recycle() {
	if s == nil || cap(s.nodes) > maxPooledReuseNodes || cap(s.cells) > maxPooledReuseNodes {
		return
	}

	held := s.storage
	if held == nil {
		held = &reuseStorage{}
	}

	clear(s.nodes)
	clear(s.recs)
	clear(s.cells)

	*held = reuseStorage{
		nodes: s.nodes[:0], recs: s.recs[:0], cells: s.cells[:0], deferred: s.deferred[:0],
		match: s.match[:0], class: s.class[:0], cellNodes: s.cellNodes[:0],
	}
	s.nodes, s.recs, s.cells, s.deferred, s.storage = nil, nil, nil, nil, nil
	s.match, s.class, s.cellNodes = nil, nil, nil

	reuseStoragePool.Put(held)
}

// resized returns a list of count entries in the backing of list. Its entries
// are not cleared.
func resized[T any](list []T, count int) []T {
	return slices.Grow(list[:0], count)[:count]
}
