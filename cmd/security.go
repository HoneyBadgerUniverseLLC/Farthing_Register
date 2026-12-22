// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/utils"
)

// SecurityUtils represents the security command
var SecurityUtils = &cli.Command{
	Name:  "security",
	Usage: "Farthing Register security utilities",
	Commands: []*cli.Command{
		{
			Name:   "gen-secret-key",
			Usage:  "Generate a random secret key",
			Action: bindAction(genSecretKey),
			Flags: []cli.Flag{
				&cli.IntFlag{
					Name:        "length",
					Aliases:     []string{"l"},
					Required:    false,
					DefaultText: "32",
					Usage:       "The length of secret key",
				},
			},
		},
	},
}

func genSecretKey(c *core.CliContext) error {
	length := c.Int("length")

	if length <= 0 {
		length = 32
	}

	secretKey, err := utils.GetRandomNumberOrLetter(length)

	if err != nil {
		return err
	}

	fmt.Printf("[Secret Key] %s\n", secretKey)

	return nil
}
