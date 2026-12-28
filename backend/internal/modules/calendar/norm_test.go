package calendar

import (
	"testing"
	"time"
)

func TestNormDays(t *testing.T) {
	tests := []struct {
		y, m, want int
		hs         []Holiday
	}{{2026, 10, 22, nil}, {2026, 11, 21, nil}, {2026, 12, 23, nil}, {2026, 11, 20, []Holiday{{Day: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC), Kind: "off"}}}}
	for _, tt := range tests {
		if got := NormDays(tt.y, tt.m, tt.hs); got != tt.want {
			t.Errorf("NormDays(%d,%d)=%d, want %d", tt.y, tt.m, got, tt.want)
		}
	}
}

func TestMakeupAndSubstituteDays(t *testing.T) {
	sat := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC) // Saturday worked to make up a day off
	mon := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC) // substitute day off
	got := NormDays(2026, 11, []Holiday{{Day: sat, Kind: KindMakeup}, {Day: mon, Kind: KindOff}, {Day: mon.AddDate(0, 0, 1), Kind: KindNote}})
	if got != 21 { // 21 weekdays + 1 makeup Saturday - 1 substitute Monday; the note changes nothing
		t.Fatalf("norm=%d, want 21", got)
	}
	if !Workday(sat, KindMakeup) || Workday(mon, KindOff) || !Workday(mon, "") || Workday(sat, "") {
		t.Fatal("Workday kinds")
	}
}
