// Package protogolden produces the protojson golden samples that hand-written
// clients are checked against (DEC-2026-118 ①).
//
// The web account client encodes and decodes AccountService messages without
// the protobuf runtime, so its JSON must agree with Go's protojson byte for
// byte in meaning: field names, enum names, int64 as strings, omitted zero
// values, presence of empty sub-messages. Build marshals a fixed set of
// messages with protojson.Marshal (the same default options the HTTP servers
// use) and writes proto/shj/v1/testdata/account_golden.json, which the
// TypeScript tests read in both directions.
//
// When a proto change alters the samples, the golden test fails. Regenerate with:
//
//	go -C server test ./internal/gen/protogolden -run TestAccountGolden -update
//
// then rerun the web tests (pnpm -C web test) and regenerate the TS enum table
// (node web/scripts/gen-proto-enums.ts) if an enum changed.
//
// Owner: shared (generated from proto/shj/v1; consumed by web/src/protocol).
package protogolden
