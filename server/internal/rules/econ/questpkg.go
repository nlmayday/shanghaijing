package econ

import (
	"fmt"

	"github.com/nlmayday/shanghaijing/server/internal/rules/build"
	"github.com/nlmayday/shanghaijing/server/internal/rules/num"
)

// QuestPackageID names a main-quest reward package (QR-L, QR-S, QR-E,
// QR-F; 02_requirements/25 §1).
type QuestPackageID string

// QuestPackage is one package as shares of the node's R_i, by component
// (25 §1: QR-L is 0.15 of the cultivation 0.75S_i/6, 0.15 of the spirit
// stone 100r_i — ceil(15r_i) — and 0.15 of the five materials — 0.75 份).
type QuestPackage struct {
	ID             QuestPackageID
	CultivationBPS num.BPS
	StoneBPS       num.BPS
	MaterialBPS    num.BPS
}

// PackageReward is one claim of a package at a node: whole cultivation
// and spirit stone, and the material credit in thousandths of a piece
// (fractional; ChapterMaterialGrant turns it into pieces).
type PackageReward struct {
	FormulaVersion string
	Cultivation    int64
	SpiritStone    int64
	MaterialMilli  int64
}

func (p Params) questPackage(id QuestPackageID) (QuestPackage, error) {
	for _, q := range p.QuestPackages {
		if q.ID == id {
			return q, nil
		}
	}
	return QuestPackage{}, fmt.Errorf("%w: quest package %q", ErrUnknown, id)
}

// QuestPackageReward is the package's reward at a node (25 §1, §2):
// cultivation ceil(share × 0.75S_i/6), spirit stone ceil(share × 100r_i),
// both exact before the single rounding; r_i is the node's major realm
// multiplier only. Material credit is share × the R_i materials, exact.
func QuestPackageReward(p Params, node build.Node, id QuestPackageID) (PackageReward, error) {
	q, err := p.questPackage(id)
	if err != nil {
		return PackageReward{}, err
	}
	r, err := p.realmOfNode(node)
	if err != nil {
		return PackageReward{}, err
	}
	rv := p.RVector
	cult, err := num.MulDiv(r.StdCultivationPerHour*int64(rv.CultivationShare)*rv.Minutes, int64(q.CultivationBPS),
		num.BPSScale*minutesPerHour*num.BPSScale, num.Ceil)
	if err != nil {
		return PackageReward{}, err
	}
	stoneBPS, err := r.Radicand.Scale(rv.StoneR*int64(q.StoneBPS), num.Ceil)
	if err != nil {
		return PackageReward{}, err
	}
	stone, err := num.DivCeil(stoneBPS, num.BPSScale)
	if err != nil {
		return PackageReward{}, err
	}
	material, err := num.MulDiv(rv.MaterialMilli, int64(q.MaterialBPS), num.BPSScale, num.Floor)
	if err != nil {
		return PackageReward{}, err
	}
	return PackageReward{FormulaVersion: p.FormulaVersion, Cultivation: cult, SpiritStone: stone,
		MaterialMilli: material}, nil
}

// ChapterMaterialGrant is the whole material pieces one quest delivers
// (25 §1): the chapter's credit so far (thousandths) plus this quest's,
// floored to pieces, less the pieces already delivered in the chapter.
// The remainder carries to the next quest; at the chapter's end it is
// dropped, since nothing delivers it.
func ChapterMaterialGrant(creditBefore, grantedBefore, credit int64) (int64, error) {
	if creditBefore < 0 || grantedBefore < 0 || credit < 0 || grantedBefore*milli > creditBefore {
		return 0, fmt.Errorf("%w: chapter credit %d granted %d credit %d", ErrBadInput, creditBefore, grantedBefore, credit)
	}
	whole, err := num.DivFloor(creditBefore+credit, milli)
	if err != nil {
		return 0, err
	}
	return whole - grantedBefore, nil
}
