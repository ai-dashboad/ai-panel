package service

import (
	"testing"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

func TestEstimateCostDetailedPeakOffPeak(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	m := data.Model{
		InputPrice: 2.0, OutputPrice: 4.0,
		OffPeakInputPrice: 1.0, OffPeakOutputPrice: 2.0,
		CacheReadPrice: 0.1, PeakEnabled: true,
	}
	// Wednesday 10:00 CST — peak
	peakAt := time.Date(2026, 3, 4, 10, 0, 0, 0, loc)
	peakCost := EstimateCostDetailed(m, 1000, 1000, 0, 0, peakAt)
	if peakCost != 6.0 { // (1000*2 + 1000*4)/1000
		t.Fatalf("peak cost want 6 got %v", peakCost)
	}
	// Saturday — off-peak
	offAt := time.Date(2026, 3, 7, 10, 0, 0, 0, loc)
	offCost := EstimateCostDetailed(m, 1000, 1000, 0, 0, offAt)
	if offCost != 3.0 {
		t.Fatalf("off-peak cost want 3 got %v", offCost)
	}
	// Cache read adds on top
	withCache := EstimateCostDetailed(m, 1000, 0, 1000, 0, peakAt)
	if withCache != 2.1 { // 1000*2/1000 + 1000*0.1/1000
		t.Fatalf("cache cost want 2.1 got %v", withCache)
	}
}

func TestIsPeakBeijingWindows(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	cases := []struct {
		h, m int
		wd   time.Weekday
		want bool
	}{
		{9, 0, time.Monday, true},
		{11, 59, time.Tuesday, true},
		{12, 0, time.Wednesday, false},
		{14, 0, time.Thursday, true},
		{17, 59, time.Friday, true},
		{18, 0, time.Friday, false},
		{10, 0, time.Saturday, false},
	}
	for _, c := range cases {
		day := 2 // Monday 2026-03-02
		switch c.wd {
		case time.Tuesday:
			day = 3
		case time.Wednesday:
			day = 4
		case time.Thursday:
			day = 5
		case time.Friday:
			day = 6
		case time.Saturday:
			day = 7
		}
		at := time.Date(2026, 3, day, c.h, c.m, 0, 0, loc)
		if got := isPeakBeijing(at); got != c.want {
			t.Fatalf("%v %02d:%02d want %v got %v", c.wd, c.h, c.m, c.want, got)
		}
	}
}
