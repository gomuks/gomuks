package upgrades

import (
	"context"
	_ "embed"
	"strings"

	"go.mau.fi/util/dbutil"
)

//go:embed 35-rtc-slot-index.sql.txt
var rtcSlotIndexSQL string

var upgradeV35 = dbutil.WrapUpgrade(-1, 35, 10, "Add index for m.rtc.slot state events", dbutil.TxnModeOn, func(ctx context.Context, db *dbutil.Database) error {
	_, err := db.Exec(ctx, rtcSlotIndexSQL)
	if err != nil {
		return err
	}
	// Thread aggregates applied before upstream's v34 have older triggers, so recreate them and recount
	_, err = db.Exec(ctx, `
		DROP VIEW IF EXISTS thread_reply;
		DROP TRIGGER IF EXISTS event_insert_fill_thread;
		DROP TRIGGER IF EXISTS event_insert_update_thread;
		DROP TRIGGER IF EXISTS event_send_complete_update_thread;
		DROP TRIGGER IF EXISTS event_redact_update_thread;
		UPDATE event SET thread_count = NULL, thread_latest_rowid = NULL WHERE thread_count IS NOT NULL;
	`)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, threadAggregatesSQL[strings.Index(threadAggregatesSQL, "CREATE VIEW"):])
	return err
})
