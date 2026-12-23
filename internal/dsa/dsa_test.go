package dsa

import (
	"errors"
	"testing"
)

func TestRingBuffer_OperationsAndWrapAround(t *testing.T) {
	rb := NewRingBuffer[int](3)

	if _, err := rb.Dequeue(); !errors.Is(err, ErrBufferEmpty) {
		t.Fatalf("mengharapkan ErrBufferEmpty, mendapat: %v", err)
	}

	for i := 1; i <= 3; i++ {
		if err := rb.Enqueue(i * 10); err != nil {
			t.Fatalf("gagal enqueue elemen %d: %v", i, err)
		}
	}

	if err := rb.Enqueue(40); !errors.Is(err, ErrBufferFull) {
		t.Fatalf("mengharapkan ErrBufferFull saat kapasitas penuh, mendapat: %v", err)
	}

	val, err := rb.Dequeue()
	if err != nil || val != 10 {
		t.Fatalf("mengharapkan 10, mendapat: %d (err: %v)", val, err)
	}

	if err := rb.Enqueue(40); err != nil {
		t.Fatalf("gagal wrap-around enqueue: %v", err)
	}

	expectedOrder := []int{20, 30, 40}
	for _, exp := range expectedOrder {
		got, err := rb.Dequeue()
		if err != nil || got != exp {
			t.Fatalf("urutan wrap-around salah: mengharapkan %d, mendapat %d", exp, got)
		}
	}

	if rb.Len() != 0 {
		t.Fatalf("buffer seharusnya kosong, panjang saat ini: %d", rb.Len())
	}
}

func TestEventScheduler_PriorityOrder(t *testing.T) {
	es := NewEventScheduler()

	arrivals := []float64{45.5, 12.0, 89.2, 12.0, 5.1}
	for idx, arr := range arrivals {
		es.ScheduleEvent(idx+1, "Client", 1460, arr, false)
	}

	prevTime := -1.0
	count := 0
	for es.HasEvents() {
		ev := es.NextEvent()
		if ev.ArrivalTimeMs < prevTime {
			t.Fatalf("Min-Heap rusak: event %.2f ms keluar setelah %.2f ms", ev.ArrivalTimeMs, prevTime)
		}
		prevTime = ev.ArrivalTimeMs
		es.ReleaseEvent(ev)
		count++
	}

	if count != len(arrivals) {
		t.Fatalf("mengharapkan %d event diproses, hanya diproses %d", len(arrivals), count)
	}
}

type dummyPacket struct {
	id   int
	size int
}

func BenchmarkRingBuffer(b *testing.B) {
	const capacity = 1024
	rb := NewRingBuffer[dummyPacket](capacity)
	pkt := dummyPacket{id: 1, size: 1460}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = rb.Enqueue(pkt)
		_, _ = rb.Dequeue()
	}
}

func BenchmarkGoChannel(b *testing.B) {
	const capacity = 1024
	ch := make(chan dummyPacket, capacity)
	pkt := dummyPacket{id: 1, size: 1460}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		ch <- pkt
		<-ch
	}
}

func BenchmarkEventSchedulerWithPool(b *testing.B) {
	es := NewEventScheduler()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		es.ScheduleEvent(i, "Client", 1460, float64(i%100), false)
		ev := es.NextEvent()
		es.ReleaseEvent(ev)
	}
}

func BenchmarkConcurrentEventSchedulers(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		es := NewEventScheduler()
		i := 0
		for pb.Next() {
			es.ScheduleEvent(i, "Server", 1460, float64(i%50), false)
			ev := es.NextEvent()
			es.ReleaseEvent(ev)
			i++
		}
	})
}
