package files

import (
	"ard/internal/activity"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const (
	ActivityDir = "activity"
	dayDuration = 24 * time.Hour
)

var _ activity.Repo = (*ActivityLogFiles)(nil)

type ActivityLogFiles struct {
	storage *Storage
}

func NewActivityLogFiles(storage *Storage) *ActivityLogFiles {
	return &ActivityLogFiles{
		storage: storage,
	}
}

func (a *ActivityLogFiles) Log(r activity.Record) error {
	// For prevent access by agent
	tryChmod(a.storage.Root(), ActivityDir, ModeARWX)
	defer tryChmod(a.storage.Root(), ActivityDir, ModeARX)

	data := []byte(r.String())

	p := resolveActivityFilePath(time.Now())

	if err := a.storage.Root().MkdirAll(filepath.Dir(p), ModeARWX); err != nil {
		return err
	}

	f, err := a.storage.Root().OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, ModeARWX)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.Write(data)
	return err
}

func (a *ActivityLogFiles) GetActivity(date time.Time) (string, error) {
	data, err := a.storage.Root().ReadFile(resolveActivityFilePath(date))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func (a *ActivityLogFiles) GetRange(
	from time.Time,
	to time.Time,
) ([]activity.Log, error) {
	logs := []activity.Log{}

	if _, err := a.storage.Root().Stat(ActivityDir); err != nil {
		// if activity folder is not exist this means in any range just has no logs
		// is not a actually error
		if errors.Is(err, fs.ErrNotExist) {
			return logs, nil
		}
		return nil, err
	}

	if to.IsZero() {
		to = time.Now()
	}

	for i := from; !i.After(to); i = i.AddDate(0, 0, 1) {
		p := resolveActivityFilePath(i)
		data, err := a.storage.Root().ReadFile(p)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		if data != nil {
			logs = append(logs, activity.Log{
				Date:    i,
				Content: string(data),
			})
		}
	}

	return logs, nil
}

func resolveActivityFilePath(t time.Time) string {
	d := t.UTC().Truncate(dayDuration)
	return filepath.Join(
		ActivityDir,
		d.Format("2006"),
		d.Format("01"),
		fmt.Sprintf("%s.md", d.Format("02")),
	)
}
