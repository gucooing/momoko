// Package games 是 Momoko 认识的全部游戏（各自的 GM 适配在 pkg/mgp/<游戏>）。
package games

import (
	"momoko/pkg/mgp"
	"momoko/pkg/mgp/azurpromilia"
	"momoko/pkg/mgp/gakumas"
	"momoko/pkg/mgp/overfield"
)

var all = map[string]mgp.Game{
	gakumas.ID:      gakumas.Game{},
	azurpromilia.ID: azurpromilia.Game{},
	overfield.ID:    overfield.Game{},
}

// Of 一款游戏的 GM 适配；Momoko 不认识这款游戏时返回 false。
func Of(id string) (mgp.Game, bool) {
	g, ok := all[id]
	return g, ok
}
