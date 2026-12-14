// Copyright 2016 Martin Hebnes Pedersen (LA5NTA). All rights reserved.
// Use of this source code is governed by the MIT-license that can be
// found in the LICENSE file.

package cli

import (
	"context"
	"log"
	"time"

	"github.com/adhocore/gronx"
	"github.com/la5nta/pat/api"
	"github.com/la5nta/pat/app"
)

type Job struct {
	expr string
	cmd  string
	next time.Time
}

func scheduleLoop(ctx context.Context, a *app.App) {
	jobs := make([]*Job, 0, len(a.Config().Schedule))
	for exprStr, cmd := range a.Config().Schedule {
		if !gronx.IsValid(exprStr) {
			log.Printf("Skipping invalid schedule expression %q", exprStr)
			continue
		}
		next, err := gronx.NextTickAfter(exprStr, time.Now(), false)
		if err != nil {
			log.Printf("Skipping invalid schedule expression %q: %v", exprStr, err)
			continue
		}
		jobs = append(jobs, &Job{exprStr, cmd, next})
	}

	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				for _, j := range jobs {
					if time.Now().Before(j.next) {
						continue
					}
					log.Printf("Executing scheduled command '%s'...", j.cmd)
					runScheduled(ctx, a.Config().ConnectVia, a.Config().ConnectAliases, j.cmd, func(cmd string) { execCmd(a, cmd) })
					j.next, _ = gronx.NextTickAfter(j.expr, time.Now(), false)
				}
			}
		}
	}()
}

// patConnect hands a session to the Pat at connect_via; tests replace it.
var patConnect = api.ConnectThroughPat

// runScheduled runs one scheduled command. With connect_via set, a connect
// goes through Pat, because Winlink's production servers turn away a client
// named Phat; if Pat can't take it, the job fails rather than dial under
// Phat's name. A Phat alias is resolved here, since Pat may not have it;
// {mycall} is left for Pat to fill, as on the page's route. Every other
// command, and every connect while connect_via is empty, runs as the
// interactive prompt would run it.
func runScheduled(ctx context.Context, connectVia string, aliases map[string]string, line string, exec func(string)) {
	cmd, param := parseCommand(line)
	if cmd != "connect" || param == "" || connectVia == "" {
		exec(line)
		return
	}
	target := param
	for seen := 0; seen < 10; seen++ { // a.Connect follows aliases the same way
		aliased, ok := aliases[target]
		if !ok {
			break
		}
		target = aliased
	}
	if err := patConnect(ctx, connectVia, target); err != nil {
		log.Printf("Scheduled connect to %s did not run: %v", param, err)
	}
}
