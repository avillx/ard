package agent

import (
	"errors"
	"time"
)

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
