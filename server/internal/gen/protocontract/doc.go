// Package protocontract locks the protocol evolution rules of proto/shj/v1
// (05_technology/01 §3 item 6; proto/shj/v1/README.md "演进"):
//
//   - every published field and enum value keeps its number, name, type and
//     cardinality; a retired one must be covered by reserved;
//   - Envelope payload numbers stay inside their owner's segment and each
//     payload declares its PayloadClass;
//   - every wire message documents its sender and trigger.
//
// The published ledger is proto/shj/v1/published.txt. After a contract task
// adds messages, regenerate it with:
//
//	go -C server test ./internal/gen/protocontract -run TestPublishedLedger -update
//
// Owner: shared (contract tasks only).
package protocontract
