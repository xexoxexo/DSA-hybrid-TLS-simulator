package dsa

import "errors"

var (
	ErrBufferFull  = errors.New("router queue overflow: packet dropped")
	ErrBufferEmpty = errors.New("router queue empty")
)

type RingBuffer[T any] struct {
	data     []T
	head     int
	tail     int
	size     int
	capacity int
}

func NewRingBuffer[T any](capacity int) *RingBuffer[T] {
	return &RingBuffer[T]{
		data:     make([]T, capacity),
		capacity: capacity,
	}
}

func (rb *RingBuffer[T]) Enqueue(item T) error {
	if rb.size == rb.capacity {
		return ErrBufferFull
	}
	rb.data[rb.tail] = item
	rb.tail = (rb.tail + 1) % rb.capacity
	rb.size++
	return nil
}

func (rb *RingBuffer[T]) Dequeue() (T, error) {
	var zero T
	if rb.size == 0 {
		return zero, ErrBufferEmpty
	}
	item := rb.data[rb.head]
	rb.data[rb.head] = zero
	rb.head = (rb.head + 1) % rb.capacity
	rb.size--
	return item, nil
}

func (rb *RingBuffer[T]) Len() int {
	return rb.size
}
