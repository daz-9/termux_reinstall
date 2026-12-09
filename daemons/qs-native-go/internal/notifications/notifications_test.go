package notifications

import (
	"testing"
	"time"
)

func TestParseDumpsysNotifications(t *testing.T) {
	now := time.Date(2026, 12, 8, 23, 15, 0, 0, time.UTC)
	tsNew := time.Date(2026, 12, 8, 23, 10, 0, 0, time.UTC).UnixMilli()
	tsOld := time.Date(2026, 12, 7, 14, 5, 0, 0, time.UTC).UnixMilli()

	raw := `
    NotificationRecord(0x01: pkg=com.termux user=UserHandle{0} id=1 tag=null importance=2 key=0|com.termux|1|null|10532: Notification(flags=ONGOING_EVENT))
            when=` + formatInt64(tsOld) + `/` + formatInt64(tsOld) + `
                android.title=String (Termux)
                android.text=String (1 session)
    NotificationRecord(0x02: pkg=com.google.android.googlequicksearchbox user=UserHandle{0} id=0 tag=s importance=2 key=0|g|0|s|10237: Notification(flags=GROUP_SUMMARY))
            when=` + formatInt64(tsNew) + `/` + formatInt64(tsNew) + `
                android.title=String (Google)
                android.text=String (You have a notification)
    NotificationRecord(0x03: pkg=com.whatsapp user=UserHandle{0} id=2 tag=null importance=4 key=0|com.whatsapp|2|null|10300: Notification(flags=AUTO_CANCEL))
            when=` + formatInt64(tsNew) + `/` + formatInt64(tsNew) + `
                android.title=SpannableString (Alice)
                android.text=SpannableString (Hey!)
`
	items := parseDumpsysNotifications(raw, now)
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2: %+v", len(items), items)
	}
	// Newest first (WhatsApp before Termux), GROUP_SUMMARY skipped.
	if items[0].App != "WhatsApp" || items[0].Title != "Alice" || items[0].Body != "Hey!" || items[0].Time != "23:10" {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
	if items[1].App != "Termux" || items[1].Time != "7 Dec 14:05" {
		t.Fatalf("unexpected second item: %+v", items[1])
	}
}

func formatInt64(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
