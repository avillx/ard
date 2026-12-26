package agent

import (
	"errors"
	"time"
)

// ErrCron is returned when cronfactory recieve some expression that can't produce cron.
var ErrCron = errors.New("cron is not support this expression")

type Cron interface {
	NextTime() time.Duration
	Expression() string
}

type CronFactory func(exp string) (Cron, error)

// MustCron use it wise.
func MustCron(expr string, f CronFactory) Cron {
	cron, err := f(expr)
	if err != nil {
		panic(err)
	}
	return cron
}
