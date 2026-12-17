package agent

import "time"

type Cron interface {
	NextTime() time.Duration
	Expression() string
}

type CronFactory func(exp string) (Cron, error)
