// Package pointstore holds the latest value of every point and the health
// of every device (design/02). v1 is one map behind a sync.RWMutex; the
// interface lets v2 swap in sharded, lock-free storage when the scale eval
// asks for it.
package pointstore

import (
	"sort"
	"sync"
	"time"
)

// Quality of a point value (contract Quality).
type Quality string

const (
	Good          Quality = "good"
	CommFail      Quality = "comm_fail"
	DecodeSuspect Quality = "decode_suspect"
	Stale         Quality = "stale"
	Bad           Quality = "bad"
	OutOfService  Quality = "out_of_service"
)

// Link states (contract DeviceSummary.link).
const (
	LinkConnecting     = "connecting"
	LinkUp             = "up"
	LinkDown           = "down"
	LinkDownstreamDown = "downstream_down"
)

// PointValue is one point's latest reading.
type PointValue struct {
	ID        string
	Value     any
	Text      *string
	Units     string
	Subsystem string
	Quality   Quality
	UpdatedAt time.Time
	Raw       []uint16 // registers behind the value (nil for bits), for /debug/raw
	RawBit    *bool
	Err       string // why quality isn't good
}

// DeviceState is a device's health and its points in config order.
type DeviceState struct {
	Key          string // site/device
	Site         string
	Family       string
	AccessTier   string
	EndpointID   string
	Timezone     string
	Link         string
	LastGoodRead *time.Time
	PollOverruns int64
	Polls        int64
	PollErrors   int64
	LastPollTime time.Duration
	Points       []PointValue
}

// Quality summarises the device: good only when every point is good.
func (d *DeviceState) Quality() Quality {
	if len(d.Points) == 0 {
		return Stale
	}
	worst := Good
	rank := map[Quality]int{Good: 0, Stale: 1, DecodeSuspect: 2, Bad: 3, OutOfService: 4, CommFail: 5}
	for _, p := range d.Points {
		if rank[p.Quality] > rank[worst] {
			worst = p.Quality
		}
	}
	return worst
}

// Point returns a point by id.
func (d *DeviceState) Point(id string) (PointValue, bool) {
	for _, p := range d.Points {
		if p.ID == id {
			return p, true
		}
	}
	return PointValue{}, false
}

// PointStore is what pollers write and the APIs read. Reads return copies.
type PointStore interface {
	// Register declares a device and its points before polling starts.
	Register(d DeviceState)
	// Update applies one poll's results and device health in one step.
	Update(key string, f func(d *DeviceState))
	Device(key string) (DeviceState, bool)
	Devices() []DeviceState // sorted by key
}

// MutexStore is the v1 PointStore.
type MutexStore struct {
	mu      sync.RWMutex
	devices map[string]*DeviceState
}

// New returns an empty store.
func New() *MutexStore { return &MutexStore{devices: map[string]*DeviceState{}} }

func (s *MutexStore) Register(d DeviceState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := d
	cp.Points = append([]PointValue(nil), d.Points...)
	s.devices[d.Key] = &cp
}

func (s *MutexStore) Update(key string, f func(d *DeviceState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.devices[key]; ok {
		f(d)
	}
}

func clone(d *DeviceState) DeviceState {
	cp := *d
	cp.Points = append([]PointValue(nil), d.Points...)
	if d.LastGoodRead != nil {
		t := *d.LastGoodRead
		cp.LastGoodRead = &t
	}
	return cp
}

func (s *MutexStore) Device(key string) (DeviceState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.devices[key]
	if !ok {
		return DeviceState{}, false
	}
	return clone(d), true
}

func (s *MutexStore) Devices() []DeviceState {
	s.mu.RLock()
	out := make([]DeviceState, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, clone(d))
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}
