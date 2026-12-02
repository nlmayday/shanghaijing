package wallet

import "fmt"

// Reservations holds the reserved amounts of one map loop
// (05_technology/02 §1.1 reserved_amount): a command accepted by the loop
// reserves what it will debit until its transaction ends, so no other
// command can spend it. Available balance = balance − reserved. The loop is
// the single writer (AGENTS.md §4), so Reservations is not safe for
// concurrent use; the facts stay in PostgreSQL and a loop restart simply
// starts with no reservations.
type Reservations struct {
	byRequest map[string]reservation
	byWallet  map[int64]int64
}

type reservation struct {
	walletID int64
	amount   int64
}

// NewReservations returns an empty set.
func NewReservations() *Reservations {
	return &Reservations{byRequest: map[string]reservation{}, byWallet: map[int64]int64{}}
}

// Reserved returns the amount reserved on a wallet.
func (r *Reservations) Reserved(walletID int64) int64 { return r.byWallet[walletID] }

// Available returns balance minus what is reserved on the wallet.
func (r *Reservations) Available(walletID, balance int64) int64 {
	return balance - r.byWallet[walletID]
}

// Reserve sets aside amount on the wallet for requestID. It fails with
// ErrInsufficientFunds when the available balance is short, and with
// ErrReservationInvalid for a non-positive amount or a request that already
// holds a reservation.
func (r *Reservations) Reserve(requestID string, walletID, balance, amount int64) error {
	if requestID == "" || amount <= 0 {
		return fmt.Errorf("%w: request %q amount %d", ErrReservationInvalid, requestID, amount)
	}
	if _, dup := r.byRequest[requestID]; dup {
		return fmt.Errorf("%w: request %q already reserved", ErrReservationInvalid, requestID)
	}
	if avail := r.Available(walletID, balance); avail < amount {
		return fmt.Errorf("%w: available %d, reserve %d", ErrInsufficientFunds, avail, amount)
	}
	r.byRequest[requestID] = reservation{walletID: walletID, amount: amount}
	r.byWallet[walletID] += amount
	return nil
}

// Release ends requestID's reservation. The loop calls it when the
// transaction ends, committed or rejected; releasing an unknown request is a
// no-op so a duplicate result does not double-release.
func (r *Reservations) Release(requestID string) {
	res, ok := r.byRequest[requestID]
	if !ok {
		return
	}
	delete(r.byRequest, requestID)
	left := r.byWallet[res.walletID] - res.amount
	if left == 0 {
		delete(r.byWallet, res.walletID)
		return
	}
	r.byWallet[res.walletID] = left
}
