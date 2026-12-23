package dsa

import (
	"container/heap"
	"sync"
)

type NetworkEvent struct {
	PacketID      int
	Sender        string
	PayloadBytes  int
	ArrivalTimeMs float64
	IsRetransmit  bool
}

// reset membersihkan field struct sebelum dikembalikan ke sync.Pool agar mencegah data bocor
func (e *NetworkEvent) reset() {
	e.PacketID = 0
	e.Sender = ""
	e.PayloadBytes = 0
	e.ArrivalTimeMs = 0
	e.IsRetransmit = false
}

// eventPool mendaur ulang objek NetworkEvent secara thread-safe
var eventPool = sync.Pool{
	New: func() any {
		return &NetworkEvent{}
	},
}

type eventHeap []*NetworkEvent

func (h eventHeap) Len() int           { return len(h) }
func (h eventHeap) Less(i, j int) bool { return h[i].ArrivalTimeMs < h[j].ArrivalTimeMs }
func (h eventHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *eventHeap) Push(x any) {
	*h = append(*h, x.(*NetworkEvent))
}

func (h *eventHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	*h = old[0 : n-1]
	return item
}

type EventScheduler struct {
	pq eventHeap
}

func NewEventScheduler() *EventScheduler {
	es := &EventScheduler{pq: make(eventHeap, 0, 64)}
	heap.Init(&es.pq)
	return es
}

// ScheduleEvent mengambil pointer NetworkEvent dari sync.Pool tanpa alokasi heap baru
func (es *EventScheduler) ScheduleEvent(packetID int, sender string, payloadBytes int, arrivalTimeMs float64, isRetransmit bool) {
	ev := eventPool.Get().(*NetworkEvent)
	ev.PacketID = packetID
	ev.Sender = sender
	ev.PayloadBytes = payloadBytes
	ev.ArrivalTimeMs = arrivalTimeMs
	ev.IsRetransmit = isRetransmit
	heap.Push(&es.pq, ev)
}

func (es *EventScheduler) NextEvent() *NetworkEvent {
	if es.pq.Len() == 0 {
		return nil
	}
	return heap.Pop(&es.pq).(*NetworkEvent)
}

// ReleaseEvent mengembalikan objek NetworkEvent yang sudah diproses ke dalam sync.Pool
func (es *EventScheduler) ReleaseEvent(ev *NetworkEvent) {
	if ev != nil {
		ev.reset()
		eventPool.Put(ev)
	}
}

func (es *EventScheduler) HasEvents() bool {
	return es.pq.Len() > 0
}
