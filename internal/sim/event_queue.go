package sim

import "container/heap"

// TimedEvent represents a future scheduled simulation event.
type TimedEvent struct {
	Day     int32
	Tick    int32
	Seq     int64
	Payload string
	Data    interface{}
	index   int
}

// EventPriorityQueue implements heap.Interface ordered by (Day, Tick, Seq).
type EventPriorityQueue []*TimedEvent

func (pq EventPriorityQueue) Len() int { return len(pq) }

func (pq EventPriorityQueue) Less(i, j int) bool {
	if pq[i].Day != pq[j].Day {
		return pq[i].Day < pq[j].Day
	}
	if pq[i].Tick != pq[j].Tick {
		return pq[i].Tick < pq[j].Tick
	}
	return pq[i].Seq < pq[j].Seq
}

func (pq EventPriorityQueue) Swap(i, j int) {
	pq[i], pq[j] = pq[j], pq[i]
	pq[i].index = i
	pq[j].index = j
}

func (pq *EventPriorityQueue) Push(x interface{}) {
	n := len(*pq)
	item := x.(*TimedEvent)
	item.index = n
	*pq = append(*pq, item)
}

func (pq *EventPriorityQueue) Pop() interface{} {
	old := *pq
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	*pq = old[0 : n-1]
	return item
}

// EventQueue wraps heap operations safely.
type EventQueue struct {
	pq     EventPriorityQueue
	seqGen int64
}

// NewEventQueue creates an initialized event queue.
func NewEventQueue() *EventQueue {
	eq := &EventQueue{
		pq: make(EventPriorityQueue, 0, 64),
	}
	heap.Init(&eq.pq)
	return eq
}

// Schedule inserts a new timed event into the min-heap.
func (eq *EventQueue) Schedule(day, tick int32, payload string, data interface{}) {
	eq.seqGen++
	evt := &TimedEvent{
		Day:     day,
		Tick:    tick,
		Seq:     eq.seqGen,
		Payload: payload,
		Data:    data,
	}
	heap.Push(&eq.pq, evt)
}

// PopDue returns events scheduled for (currentDay, currentTick) or earlier.
func (eq *EventQueue) PopDue(currentDay, currentTick int32) []*TimedEvent {
	var due []*TimedEvent
	for len(eq.pq) > 0 {
		top := eq.pq[0]
		if top.Day > currentDay || (top.Day == currentDay && top.Tick > currentTick) {
			break
		}
		item := heap.Pop(&eq.pq).(*TimedEvent)
		due = append(due, item)
	}
	return due
}

// Len returns remaining event count.
func (eq *EventQueue) Len() int {
	return eq.pq.Len()
}
