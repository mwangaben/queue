package queue

import (
	"fmt"
	"reflect"
	"sync"
)

var (
	registry = make(map[string]reflect.Type)
	mu       sync.RWMutex
)

// Register adds a Job type to the registry so the worker can instantiate it from JSON.
// You MUST call this in your main.go or init() for every job type.
func Register(j Job) {
	mu.Lock()
	defer mu.Unlock()

	t := reflect.TypeOf(j)
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	registry[t.Name()] = t
}

// Resolve creates a new instance of a Job based on its type name.
func Resolve(typeName string) (Job, error) {
	mu.RLock()
	defer mu.RUnlock()

	t, ok := registry[typeName]
	if !ok {
		return nil, fmt.Errorf("queue: job type %q not registered", typeName)
	}

	// Create a new pointer to the struct type
	return reflect.New(t).Interface().(Job), nil
}
