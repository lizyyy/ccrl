// SPDX-License-Identifier: AGPL-3.0-only
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, version 3.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
// See the GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package config

import (
	"os"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/spf13/pflag"
	"github.com/trim21/errgo"
	"go.uber.org/zap"

	"github.com/bangumi/server/internal/pkg/logger"
)

func AppConfigReader(appType string) func() (AppConfig, error) {
	return func() (AppConfig, error) {
		c, fromFile, err := newAppConfig()
		if err != nil {
			return AppConfig{}, err
		}
		c.AppType = appType
		if err := ValidateConfig(&c, fromFile); err != nil {
			return AppConfig{}, err
		}
		return c, nil
	}
}

// NewAppConfig loads config from --config file or environment variables.
func NewAppConfig() (AppConfig, error) {
	cfg, _, err := newAppConfig()
	return cfg, err
}

func newAppConfig() (AppConfig, bool, error) {
	cli := pflag.NewFlagSet(os.Args[0], pflag.ContinueOnError)
	var config = cli.String("config", "", "config file location, optional")
	_ = cli.Parse(os.Args[1:])

	fromFile := *config != ""
	var cfg AppConfig
	var err error
	if fromFile {
		logger.Info("reading app config file", zap.Stringp("config", config))
		err = errgo.Wrap(cleanenv.ReadConfig(*config, &cfg), "ReadConfig")
	} else {
		err = errgo.Wrap(cleanenv.ReadEnv(&cfg), "ReadEnv")
	}

	if err != nil {
		return AppConfig{}, false, err
	}

	return cfg, fromFile, nil
}
