// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
)

func bindAction(fn core.CliHandlerFunc) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		c := core.WrapCilContext(ctx, cmd)
		return fn(c)
	}
}
