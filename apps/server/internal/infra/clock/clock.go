package clock

import "time"

type Clock interface {
	Now() time.Time
}

type System struct{}

func (System) Now() time.Time {
	return time.Now()
}

func NowMillis(c Clock) int64 {
	if c == nil {
		c = System{}
	}
	return c.Now().UnixMilli()
}

func ISO(c Clock) string {
	if c == nil {
		c = System{}
	}
	return c.Now().UTC().Format(time.RFC3339Nano)
}

func MillisToISO(ms int64) string {
	return time.UnixMilli(ms).UTC().Format(time.RFC3339Nano)
}
