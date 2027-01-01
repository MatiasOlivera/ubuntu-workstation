package phase

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnknownResource signals a serialized resource with no declared slot.
var ErrUnknownResource = errors.New("unknown serialized resource")

// ResourceLocker admits one holder at a time per serialized machine resource.
type ResourceLocker struct {
	slots map[string]chan struct{}
}

// NewResourceLocker returns a locker with one slot for each serialized install method.
func NewResourceLocker() *ResourceLocker {
	return &ResourceLocker{
		slots: map[string]chan struct{}{
			"apt":     make(chan struct{}, 1),
			"flatpak": make(chan struct{}, 1),
			"snap":    make(chan struct{}, 1),
		},
	}
}

// Acquire waits for exclusive use of resource and returns its release function.
// An empty resource needs no serialization.
func (l *ResourceLocker) Acquire(ctx context.Context, resource string) (func(), error) {
	if resource == "" {
		return func() {}, nil
	}
	slot, ok := l.slots[resource]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownResource, resource)
	}
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
