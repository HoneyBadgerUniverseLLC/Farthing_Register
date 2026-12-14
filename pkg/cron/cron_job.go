// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package cron

import (
	"fmt"
	"time"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/duplicatechecker"
	"github.com/James-HoneyBadger/honey-ledger/pkg/log"
	"github.com/James-HoneyBadger/honey-ledger/pkg/utils"
)

// CronJob represents the cron job instance
type CronJob struct {
	Name                  string
	Description           string
	ExclusiveLedgerAccess bool
	Period                CronJobPeriod
	Run                   func(*core.CronContext) error
}

func (j *CronJob) doRun() {
	release, ok := core.TryLedgerAccess(j.ExclusiveLedgerAccess)
	if !ok {
		return
	}
	defer release()
	start := time.Now()
	c := core.NewCronJobContext(j.Name, j.Period.GetInterval())

	if duplicatechecker.Container.IsEnabled() {
		localAddr, err := utils.GetLocalIPAddressesString()

		if err != nil {
			log.Warnf(c, "[cron_job.doRun] job \"%s\" cannot get local ipv4 address, because %s", j.Name, err.Error())
			return
		}

		currentInfo := fmt.Sprintf("ip: %s, startTime: %d", localAddr, time.Now().Unix())
		found, runningInfo := duplicatechecker.Container.GetOrSetCronJobRunningInfo(j.Name, currentInfo, j.Period.GetInterval())

		if found {
			log.Warnf(c, "[cron_job.doRun] job \"%s\" is already running (%s)", j.Name, runningInfo)
			return
		}
	}

	err := j.Run(c)

	now := time.Now()

	if err != nil {
		log.Errorf(c, "[cron_job.doRun] failed to run job \"%s\", because %s", j.Name, err.Error())
		return
	}

	cost := now.Sub(start).Nanoseconds() / 1e6
	log.Infof(c, "[cron_job.doRun] run job \"%s\" successfully, cost %dms", j.Name, cost)
}
