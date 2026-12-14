//go:build !darwin && !windows && !(linux && desktop)

package dg_ability_desktop

import (
	"context"
	"errors"

	"github.com/0xdevelop/dsh_go/dg_ability/dg_ability_desktop/dg_ability_desktop_model"
)

func DGAvailable() bool { return false }

func dgRun(_ context.Context, _ dg_ability_desktop_model.DGOptions) error {
	return errors.New("desktop shell is not included in this build")
}

func dgOpenManager() {}
