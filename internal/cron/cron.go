package cron

import (
	"ard/internal/agent"
	"fmt"
	"time"

	robcron "github.com/robfig/cron/v3"
)

type RobfigCron struct {
	expression string
	schedule   robcron.Schedule
}

var _ agent.CronFactory = NewCron

// NewCron is wraps NewRobfigCron for an implementaion of agent.Cronfactory.
func NewCron(expression string) (agent.Cron, error) { return NewRobfigCron(expression) }

func NewRobfigCron(expr string) (*RobfigCron, error) {
	parser := robcron.NewParser(
		robcron.Minute |
			robcron.Hour |
			robcron.Dom |
			robcron.Month |
			robcron.Dow,
	)

	sched, err := parser.Parse(expr)
	if err != nil {
		return nil, fmt.Errorf("expression %q: %w. %w", expr, err, agent.ErrCron)
	}

	return &RobfigCron{
		schedule:   sched,
		expression: expr,
	}, nil
}

func (r *RobfigCron) NextTime() time.Duration {
	now := time.Now()
	next := r.schedule.Next(now)
	nextLocal := next.In(now.Location())
	return nextLocal.Sub(now)
}

func (r *RobfigCron) Expression() string {
	return r.expression
}
