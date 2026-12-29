package main

import (
	"context"

	"github.com/nlmayday/shanghaijing/server/cmd/internal/worldload"
	"github.com/nlmayday/shanghaijing/server/internal/account"
	"github.com/nlmayday/shanghaijing/server/internal/asset/tx"
	"github.com/nlmayday/shanghaijing/server/internal/domain/announce"
	"github.com/nlmayday/shanghaijing/server/internal/domain/inventory"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata"
	"github.com/nlmayday/shanghaijing/server/internal/gamedata/bind"
	"github.com/nlmayday/shanghaijing/server/internal/gmapi"
	"github.com/nlmayday/shanghaijing/server/internal/platform/log"
	"github.com/nlmayday/shanghaijing/server/internal/world"
	"github.com/nlmayday/shanghaijing/server/internal/world/mapdata"
)

// prepared is everything assembled from files and the environment before
// any store is contacted: a process that cannot assemble stops here.
type prepared struct {
	s             settings
	snap          *gamedata.Snapshot
	configHash    string
	configVersion string
	mapIDs        []string
	runtime       *world.Runtime
	accountCfg    account.Config
	authRate      bind.AuthRate
	net           bind.WorldNet
	antiCheat     bind.AntiCheat
	// assetTx is ASSET-TX-V1: the asset executor, commit pool and result
	// clean-up settings (P2-B04).
	assetTx tx.Params
	// inventory is account/inventory_rules: container capacities and the
	// initial assets of a new character (P2-B05).
	inventory inventory.Rules
	// testRename is liveops/test_character_rename (GM RenameTestCharacters,
	// 总指挥 2026-12-08).
	testRename gmapi.TestRenameRules
	// servers and notices are liveops/servers and liveops/announcement:
	// the login page's server list and configured announcements (P2-B18).
	servers []account.ServerEntry
	notices []announce.Entry
	// transport is npc/transport with its references and landings the
	// spawn points of the maps run here (P2-B12 TELEPORT).
	transport bind.Transport
	landings  mapLandings
	// rangeFields are the test range fields (map_type TEST_RANGE, P1-D15
	// follow-up) by map ID: the world opens private ranges on them; they
	// are in no map list, landing table or health report.
	rangeFields map[string]*mapdata.Map
	// shops is npc/offers with its services, NPCs and price inputs (P2-B10
	// SHOP_BUY, SHOP_BUY_UNDO).
	shops bind.Shops
	// buyback is the NPC sale and buyback rules (P2-B11).
	buyback bind.Buyback
	// debugUnlock and gmDisabled follow the environment: formal
	// environments get neither GM debug unlocks nor GM debug commands
	// (DEC-2026-106①, P1-D07).
	debugUnlock bool
	gmDisabled  bool
}

// prepare validates the environment policies, loads and binds the
// configuration, bakes the maps and assembles the world runtime.
func prepare(ctx context.Context, s settings, logger log.Logger) (*prepared, error) {
	p := &prepared{s: s, debugUnlock: !s.env.Formal(), gmDisabled: s.env.Formal()}
	// Environment policies first: they need no configuration.
	words, err := account.LoadSensitiveWords(s.env, s.getenv)
	if err != nil {
		return nil, err
	}
	realName, err := account.NewDevPassthrough(ctx, s.env, logger)
	if err != nil {
		return nil, err
	}
	if p.snap, err = loadConfig(s); err != nil {
		return nil, err
	}
	p.configHash, p.configVersion = p.snap.Hash(), p.snap.Version()
	if err := p.bindAccount(words, realName); err != nil {
		return nil, err
	}
	if err := p.bindNetwork(); err != nil {
		return nil, err
	}
	if p.assetTx, err = tx.BindParams(p.snap); err != nil {
		return nil, err
	}
	if p.inventory, err = inventory.BindRules(p.snap); err != nil {
		return nil, err
	}
	p.accountCfg.InitialAssets = p.inventory.InitialAssets()
	if p.testRename, err = gmapi.BindTestRenameRules(p.snap); err != nil {
		return nil, err
	}
	if p.servers, err = account.BindServers(p.snap); err != nil {
		return nil, err
	}
	if p.notices, err = announce.BindConfig(p.snap); err != nil {
		return nil, err
	}
	maps, err := loadMaps(s.mapsDir, p.snap)
	if err != nil {
		return nil, err
	}
	if p.transport, err = bind.BindTransport(p.snap); err != nil {
		return nil, err
	}
	if p.shops, err = bind.BindShops(p.snap); err != nil {
		return nil, err
	}
	if p.buyback, err = bind.BindBuyback(p.snap); err != nil {
		return nil, err
	}
	inputs := make([]world.MapInput, 0, len(maps))
	p.landings, p.rangeFields = mapLandings{}, map[string]*mapdata.Map{}
	for _, m := range maps {
		inputs = append(inputs, m.input)
		if m.input.Map.IsTestRange() {
			p.rangeFields[m.id] = m.input.Map
			continue
		}
		p.mapIDs = append(p.mapIDs, m.id)
		p.landings[m.id] = m.input.Map
	}
	if p.runtime, err = world.Assemble(p.snap, world.Options{Maps: inputs, DebugUnlock: p.debugUnlock,
		Environment: string(s.env)}); err != nil {
		return nil, err
	}
	return p, nil
}

func loadConfig(s settings) (*gamedata.Snapshot, error) {
	return worldload.Config(s.configDir, s.schemaDir)
}

func (p *prepared) bindAccount(words []string, realName account.RealNameChecker) error {
	pw, err := account.BindPasswordParams(p.snap)
	if err != nil {
		return err
	}
	sess, err := account.BindSessionParams(p.snap)
	if err != nil {
		return err
	}
	rules, err := account.BindCharacterRules(p.snap, words)
	if err != nil {
		return err
	}
	if p.authRate, err = bind.BindAuthRate(p.snap); err != nil {
		return err
	}
	deletion, err := account.BindDeletionRules(p.snap)
	if err != nil {
		return err
	}
	agreement, err := account.BindAgreement(p.snap)
	if err != nil {
		return err
	}
	p.accountCfg = account.Config{Env: p.s.env, Argon2: pw.Argon2, Policy: pw.Policy, RealName: realName, Session: sess,
		Characters: rules, HashConcurrency: p.s.hashConcurrency, HashWait: hashWait, Deletion: deletion,
		Agreement: agreement}
	return nil
}

func (p *prepared) bindNetwork() error {
	var err error
	if p.net, err = bind.BindWorldNet(p.snap); err != nil {
		return err
	}
	p.antiCheat, err = bind.BindAntiCheat(p.snap)
	return err
}
