// Purpose: Define request admission and conversation ownership under the service's existing mutex.
// Pattern: Plain feature-owned state aggregates.
// Usage: Service use cases mutate these registries while lifecycle operations release their resources.
// Related: internal/commands/server/service.go, internal/commands/server/tasks.go, internal/commands/server/lifecycle.go.
package server

import "github.com/keonho-kim/meca/internal/runtime/receipt"

type requestRegistry struct {
	active     map[string]*request
	bySession  map[string]*request
	admissions chan struct{}
	last       *receipt.Task
	admitting  string
}

type conversationRegistry struct {
	conversation *Conversation
	jobs         map[string]*Conversation
	retiring     map[string]chan struct{}
}

// The service lock covers both indexes and the transition to the last receipt.
// Only these methods publish or retire a live writer.
func (r *requestRegistry) register(req *request) {
	if r.active == nil {
		r.active = make(map[string]*request)
		r.bySession = make(map[string]*request)
	}
	r.active[req.task.ID] = req
	r.bySession[req.task.Session] = req
}

func (r *requestRegistry) finish(task receipt.Task) {
	r.last = &task
	delete(r.active, task.ID)
	delete(r.bySession, task.Session)
	if len(r.active) == 0 {
		r.active, r.bySession = nil, nil
	}
}

func (r *requestRegistry) find(id string) (receipt.Task, bool) {
	if req := r.active[id]; req != nil {
		return req.task, true
	}
	if r.last != nil && r.last.ID == id {
		return *r.last, true
	}
	return receipt.Task{}, false
}

func (r *conversationRegistry) keep(c *Conversation) {
	if r.jobs == nil {
		r.jobs = make(map[string]*Conversation)
	}
	r.jobs[c.Runtime.Session.ID] = c
}
