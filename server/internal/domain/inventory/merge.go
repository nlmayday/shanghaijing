package inventory

import (
	"context"
	"slices"

	"github.com/nlmayday/shanghaijing/server/internal/asset/instance"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	pb "github.com/nlmayday/shanghaijing/server/internal/gen/pb/shj/v1"
)

// merge moves as much of the from stack into the into stack as the
// template's single-slot limit allows (15 §6.1); the rest stays in from
// (asset_commands.proto StackMerge). Same template, binding, bound owner,
// source class and expiry only (instance.CanStack), so a merge never loses
// a binding. A target already at the limit is BAG_SLOT_INVALID, as the
// primitive's stack-limit refusal.
func (h handlers) merge(ctx context.Context, w *tx.Work) (tx.Outcome, error) {
	b := w.Cmd.Body.GetStackMerge()
	c := h.begin(w)
	from, okFrom := c.target(b.GetFromStackId())
	into, okInto := c.target(b.GetIntoStackId())
	if b == nil || !okFrom || !okInto || from == into {
		return invalid()
	}
	got, err := c.st.Lock(ctx, from, into)
	if err != nil {
		return c.fail(ctx, err)
	}
	s, d := got[from], got[into]
	if !c.owns(s) || !c.owns(d) {
		return reject(pb.ErrorCode_ERROR_CODE_ASSET_NOT_FOUND)
	}
	kinds := containerKinds(s, d)
	if err := instance.CanStack(s, d); err != nil {
		return c.fail(ctx, err, kinds...)
	}
	if s.Locked != d.Locked {
		// Merging across lock states would unlock the locked amount (or
		// lock the other) without an ITEM_UNLOCK: refused (15 §6.2).
		return reject(pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH)
	}
	limit, known := h.d.Stacks.StackLimit(d.TemplateID)
	if !known {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_STACK_MISMATCH)
	}
	amount := min(s.Amount, limit-d.Amount)
	if amount < 1 {
		return reject(pb.ErrorCode_ERROR_CODE_BAG_SLOT_INVALID)
	}
	exp := c.expected()
	if _, _, err := instance.Merge(ctx, c.st, c.op, from, versionOr(exp, s), into, versionOr(exp, d), amount, limit); err != nil {
		return c.fail(ctx, err, kinds...)
	}
	return c.done(ctx, kinds...)
}

// versionOr is the client's expected version of it, or its current one
// when the client sent none.
func versionOr(exp map[int64]int64, it instance.Item) int64 {
	if v, has := exp[it.ID]; has {
		return v
	}
	return it.Version
}

// containerKinds lists the distinct protocol container kinds the items
// sit in, for the result views.
func containerKinds(items ...instance.Item) []pb.ContainerKind {
	var out []pb.ContainerKind
	for _, it := range items {
		k := pb.ContainerKind(pb.ContainerKind_value["CONTAINER_KIND_"+it.Place.ContainerKind])
		if k != pb.ContainerKind_CONTAINER_KIND_UNSPECIFIED && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}
