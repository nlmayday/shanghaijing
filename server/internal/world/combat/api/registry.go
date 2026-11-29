package api

import (
	"fmt"
	"maps"
	"slices"
)

// Registry maps behavior_id and handler_id to content modules (P1-S06). It
// is built once at start-up in cmd/shj-gameserver from each content
// package's Register function, then handed to the world read-only: the
// world reaches content only through it. An empty key means the generic
// behaviour or handler and is never registered. There is no global
// registry and no init-time registration.
//
// Registry is not safe for concurrent registration; lookups after start-up
// are read-only and may run from any map loop.
type Registry struct {
	skills  map[BehaviorID]SkillBehavior
	effects map[HandlerID]EffectHandler
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{
		skills:  map[BehaviorID]SkillBehavior{},
		effects: map[HandlerID]EffectHandler{},
	}
}

// RegisterSkill adds a skill behaviour. Empty keys, nil behaviours and
// duplicate keys are errors (start-up fails, P1-A17).
func (r *Registry) RegisterSkill(id BehaviorID, b SkillBehavior) error {
	if b == nil {
		return fmt.Errorf("api: register skill behaviour %q: nil behaviour", id)
	}
	return register(r.skills, id, b, "skill behaviour")
}

// RegisterEffect adds an effect handler, with the same rules.
func (r *Registry) RegisterEffect(id HandlerID, h EffectHandler) error {
	if h == nil {
		return fmt.Errorf("api: register effect handler %q: nil handler", id)
	}
	return register(r.effects, id, h, "effect handler")
}

func register[K ~string, V any](m map[K]V, id K, v V, what string) error {
	if id == "" {
		return fmt.Errorf("api: register %s: empty key (empty means generic)", what)
	}
	if _, dup := m[id]; dup {
		return fmt.Errorf("api: register %s %q: duplicate key", what, id)
	}
	m[id] = v
	return nil
}

// Skill returns the behaviour for id; ok is false for "" (generic) and for
// unknown keys.
func (r *Registry) Skill(id BehaviorID) (SkillBehavior, bool) {
	b, ok := r.skills[id]
	return b, ok
}

// Effect returns the handler for id; ok is false for "" and unknown keys.
func (r *Registry) Effect(id HandlerID) (EffectHandler, bool) {
	h, ok := r.effects[id]
	return h, ok
}

// SkillKeys returns the registered behaviour keys, sorted. Configuration
// checks use it: a skills.behavior_id not listed here fails the check.
func (r *Registry) SkillKeys() []BehaviorID {
	return slices.Sorted(maps.Keys(r.skills))
}

// EffectKeys returns the registered handler keys, sorted.
func (r *Registry) EffectKeys() []HandlerID {
	return slices.Sorted(maps.Keys(r.effects))
}
