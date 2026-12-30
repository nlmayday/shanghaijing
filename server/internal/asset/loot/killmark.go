package loot

import (
	"context"
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/asset/lootplan"
)

// killIsTest reports whether a death belongs to a test account (ISS-407②,
// 总指挥 2026-12-31): its owner character, a qualified participant or a
// grant recipient is a test account's character. Its drops are then
// test-marked when the settlement creates them, and keep the mark
// whoever picks them up. The reads go through the pool before the
// transaction, as recipients' do; grant recipients are already resolved.
func (s *Service) killIsTest(ctx context.Context, p lootplan.Plan, recips map[int64]recipient) (bool, error) {
	for _, r := range recips {
		if r.test {
			return true, nil
		}
	}
	chars := append([]int64(nil), p.Attribution.Eligible...)
	if p.Attribution.Owner.Kind == lootplan.OwnerCharacter {
		chars = append(chars, p.Attribution.Owner.CharacterID)
	}
	for _, c := range chars {
		if _, done := recips[c]; done || c == 0 {
			continue
		}
		test, err := s.characterIsTest(ctx, c)
		if err != nil || test {
			return test, err
		}
	}
	return false, nil
}

func (s *Service) characterIsTest(ctx context.Context, char int64) (bool, error) {
	acct, err := s.d.Accounts.AccountOf(ctx, char)
	if err != nil {
		return false, fmt.Errorf("loot: account of %d: %w", char, err)
	}
	if acct == 0 {
		return false, nil
	}
	test, err := s.d.Tests.IsTestAccount(ctx, acct)
	if err != nil {
		return false, fmt.Errorf("loot: test mark of account %d: %w", acct, err)
	}
	return test, nil
}
